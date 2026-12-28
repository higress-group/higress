package utils

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/resp"
)

// A selection script increments the host it picks before the plugin learns
// which host that is. If the stream ends before the Eval callback runs, the
// callback never runs and nothing in the context names the host to decrement.
//
// To release that increment, each selection script also records its choice under
// a per-request pending key, and the plugin remembers the key in the context
// until the callback runs. HandleHttpStreamDone releases a selection that is
// still pending with ReleasePendingSelectionLua.
//
// The value of a pending key is one of:
//   - "selected:<host>", written by a selection script after its increment;
//   - "cancelled", written by the release script when it runs first. The
//     selection script then selects nothing.
//
// The prefix keeps a host name from ever reading as a cancellation. Together
// they make the outcome independent of the order in which Redis runs the two
// scripts.
const (
	pendingSelectionContextKey = "pending_selection_key"

	// PendingSelectionTTLSeconds bounds how long a recorded choice waits for its
	// callback or release. Both normally follow within the Redis call timeout.
	PendingSelectionTTLSeconds = 600
	// CancelledSelectionTTLSeconds bounds how long a cancellation waits for the
	// selection script. The Redis call timeout does not limit when Redis runs a
	// command that is already queued, so this is far longer. A script that runs
	// even later leaves its increment behind. A longer TTL would keep more keys:
	// each selection that Redis never runs leaves one for this long.
	CancelledSelectionTTLSeconds = 300

	// ReleasePendingSelectionLua decrements the host recorded under the pending
	// key KEYS[2] in the counter hash KEYS[1] and deletes the key. If no host is
	// recorded yet, it cancels the selection for ARGV[1] seconds.
	ReleasePendingSelectionLua = `local choice = redis.call("GET", KEYS[2])
if not choice then
    redis.call("SET", KEYS[2], "cancelled", "EX", ARGV[1])
    return ""
end
if string.sub(choice, 1, 9) ~= "selected:" then
    return ""
end
local host = string.sub(choice, 10)
redis.call("DEL", KEYS[2])
redis.call("HINCRBY", KEYS[1], host, -1)
return host`
)

type pendingSelectionClient interface {
	Eval(script string, numkeys int, keys, args []interface{}, callback wrapper.RedisResponseCallback) error
	Del(key string, callback wrapper.RedisResponseCallback) error
}

// NewPendingSelectionKey returns a per-request pending key for the counter hash counterKey.
func NewPendingSelectionKey(counterKey string) string {
	return fmt.Sprintf("%s:pending:%s", counterKey, uuid.NewString())
}

// MarkSelectionPending is called before the selection Eval for pendingKey is dispatched.
func MarkSelectionPending(ctx wrapper.HttpContext, pendingKey string) {
	ctx.SetContext(pendingSelectionContextKey, pendingKey)
}

// ClearPendingSelection is called when the selection Eval could not be
// dispatched, so there is nothing to release.
func ClearPendingSelection(ctx wrapper.HttpContext) {
	ctx.SetContext(pendingSelectionContextKey, "")
}

// FinishPendingSelection is called first in the selection callback. It reports
// false if the selection was already released. The callback must then return at
// once: any decrement it made would be a second one.
//
// On a reply, the callback owns the increment from then on, so the pending key
// is deleted. On an error or a timeout, the script may have run or may still
// run, and the callback cannot know the host. The selection then stays pending
// and HandleHttpStreamDone releases it. It is not released here: after a call
// timeout Envoy closes the Redis connection, and a command sent from this
// callback would fail together with that connection.
func FinishPendingSelection(ctx wrapper.HttpContext, client pendingSelectionClient, response resp.Value) bool {
	pendingKey, _ := ctx.GetContext(pendingSelectionContextKey).(string)
	if pendingKey == "" {
		return false
	}
	if response.Error() != nil {
		return true
	}
	ClearPendingSelection(ctx)
	if err := client.Del(pendingKey, nil); err != nil {
		log.Errorf("cannot delete the pending selection key %s: %v", pendingKey, err)
	}
	return true
}

// ReleasePendingSelection is called from HandleHttpStreamDone. If the selection
// callback has not run, or got an error, it releases the increment the selection
// script made or will make, and reports true.
func ReleasePendingSelection(ctx wrapper.HttpContext, client pendingSelectionClient, counterKey string) bool {
	pendingKey, _ := ctx.GetContext(pendingSelectionContextKey).(string)
	if pendingKey == "" {
		return false
	}
	ClearPendingSelection(ctx)
	keys := []interface{}{counterKey, pendingKey}
	args := []interface{}{CancelledSelectionTTLSeconds}
	if err := client.Eval(ReleasePendingSelectionLua, len(keys), keys, args, nil); err != nil {
		log.Errorf("cannot release the pending selection %s: %v", pendingKey, err)
	}
	return true
}
