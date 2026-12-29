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
	// callback or release. After an error reply the release waits for the end of
	// the stream, so this must exceed the longest observable stream plus the time
	// the release takes to reach Redis. The key is normally deleted as soon as the
	// reply arrives.
	PendingSelectionTTLSeconds = 86400
	// CancelledSelectionTTLSeconds bounds the time from the end of the stream to
	// the moment Redis runs a selection script that is still queued. After a call
	// timeout the release uses a new connection, so Redis may run it before the
	// script if the bytes of the old connection are delayed on their way. No limit
	// for that delay is known. A script that runs even later leaves its increment
	// behind. A longer TTL would keep more keys: each selection that Redis never
	// runs leaves one for this long.
	CancelledSelectionTTLSeconds = 3600

	// ReleasePendingSelectionLua decrements the host recorded under the pending
	// key KEYS[2] in the counter hash KEYS[1] and deletes the key. A counter that
	// expired in the meantime is not created again. If no host is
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
if redis.call("HEXISTS", KEYS[1], host) == 1 then
    redis.call("HINCRBY", KEYS[1], host, -1)
end
return host`
)

type pendingSelectionClient interface {
	Eval(script string, numkeys int, keys, args []interface{}, callback wrapper.RedisResponseCallback) error
	Del(key string, callback wrapper.RedisResponseCallback) error
}

// EvalSelection dispatches a selection script that increments a field of the
// hash counterKey. The script gets the pending key and its TTL as ARGV[1] and
// ARGV[2], followed by params. callback does not run for a selection that was
// already released: any decrement it made would be a second one.
//
// If a host is named in the reply, callback owns the increment, and nothing is
// released later. This includes a truncated reply that names only the host:
// callback compensates it, so a release would be a second decrement. On an error, a
// timeout or a reply without a host, the script may have run or may still run,
// and callback cannot know the host. The selection then stays pending and
// HandleHttpStreamDone releases it. It is not released from the callback: after
// a call timeout Envoy closes the Redis connection, and a command sent at that
// moment would fail together with that connection.
func EvalSelection(ctx wrapper.HttpContext, client pendingSelectionClient, script, counterKey string, keys, params []interface{}, callback wrapper.RedisResponseCallback) error {
	pendingKey := fmt.Sprintf("%s:pending:%s", counterKey, uuid.NewString())
	args := append([]interface{}{pendingKey, PendingSelectionTTLSeconds}, params...)
	ctx.SetContext(pendingSelectionContextKey, pendingKey)
	err := client.Eval(script, len(keys), keys, args, func(response resp.Value) {
		if pending, _ := ctx.GetContext(pendingSelectionContextKey).(string); pending == "" {
			return
		}
		if selectedHost(response) != "" {
			ctx.SetContext(pendingSelectionContextKey, "")
			if err := client.Del(pendingKey, nil); err != nil {
				log.Errorf("cannot delete the pending selection key %s: %v", pendingKey, err)
			}
		}
		callback(response)
	})
	if err != nil {
		// Nothing was sent, so there is nothing to release.
		ctx.SetContext(pendingSelectionContextKey, "")
	}
	return err
}

// selectedHost returns the host named in the reply of a selection script, which
// is the reply itself or the first element of an array.
func selectedHost(response resp.Value) string {
	if response.Error() != nil {
		return ""
	}
	if response.Type() == resp.Array {
		values := response.Array()
		if len(values) == 0 {
			return ""
		}
		return values[0].String()
	}
	return response.String()
}

// ReleasePendingSelection is called from HandleHttpStreamDone. If the selection
// callback has not run, or got no host, it releases the increment the selection
// script made or will make, and reports true. This is best effort: a release that
// does not reach Redis is not repeated.
func ReleasePendingSelection(ctx wrapper.HttpContext, client pendingSelectionClient, counterKey string) bool {
	pendingKey, _ := ctx.GetContext(pendingSelectionContextKey).(string)
	if pendingKey == "" {
		return false
	}
	ctx.SetContext(pendingSelectionContextKey, "")
	keys := []interface{}{counterKey, pendingKey}
	args := []interface{}{CancelledSelectionTTLSeconds}
	if err := client.Eval(ReleasePendingSelectionLua, len(keys), keys, args, nil); err != nil {
		log.Errorf("cannot release the pending selection %s: %v", pendingKey, err)
	}
	return true
}
