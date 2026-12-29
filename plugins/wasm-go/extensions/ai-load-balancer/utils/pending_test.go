package utils_test

import (
	"errors"
	"testing"
	"time"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/internal/redistest"
	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/utils"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/resp"
)

const (
	counterKey = "counters"
	otherLoad  = 3 // requests of other streams on the same host

	// selectLua keeps to the contract of a selection script and picks KEYS[2].
	selectLua = `if redis.call("GET", ARGV[1]) == "cancelled" then
    redis.call("DEL", ARGV[1])
    return ""
end
redis.call("HINCRBY", KEYS[1], KEYS[2], 1)
redis.call("SET", ARGV[1], "selected:" .. KEYS[2], "EX", ARGV[2])
return KEYS[2]`
)

func newRedis(t *testing.T) *redistest.Client {
	redis := redistest.New(t)
	redis.Server.HSet(counterKey, "host-a:80", "3")
	return redis
}

// evalSelection selects host and returns the replies its callback got.
func evalSelection(t *testing.T, ctx wrapper.HttpContext, redis *redistest.Client, host string) *[]resp.Value {
	t.Helper()
	var replies []resp.Value
	require.NoError(t, utils.EvalSelection(ctx, redis, selectLua, counterKey, []interface{}{counterKey, host}, nil,
		func(reply resp.Value) { replies = append(replies, reply) }))
	return &replies
}

func TestEvalSelection(t *testing.T) {
	cases := map[string]struct {
		callbacks int
		// owned is true if the callback has to decrement the counter itself.
		owned bool
	}{
		"normal":                              {callbacks: 1, owned: true},
		"abort, late reply":                   {},
		"abort before eval runs":              {},
		"timeout after eval ran, long stream": {callbacks: 1},
		"timeout before eval runs":            {callbacks: 1},
		"reply without a host":                {callbacks: 1},
	}
	require.Len(t, cases, len(redistest.Legs))
	for name, leg := range redistest.Legs {
		t.Run(name, func(t *testing.T) {
			want, ok := cases[name]
			require.True(t, ok)
			redis := newRedis(t)
			redis.Use(leg)
			ctx := redistest.NewContext()
			replies := evalSelection(t, ctx, redis, "host-a:80")

			require.Equal(t, !want.owned, utils.ReleasePendingSelection(ctx, redis, counterKey))
			require.False(t, utils.ReleasePendingSelection(ctx, redis, counterKey), "only one release")
			redis.AfterStreamDone()

			require.Len(t, *replies, want.callbacks, "no callback after a release")
			load := otherLoad
			if want.owned {
				load++
			}
			require.Equal(t, load, redis.Sum(counterKey))
			require.Empty(t, redis.PendingKeys())
		})
	}
}

// After a call timeout Envoy closes the Redis connection. A release sent from
// the callback would fail with that connection, so it waits for the stream end.
func TestErrorCallbackSendsNoRelease(t *testing.T) {
	redis := newRedis(t)
	redis.Use(redistest.Legs["timeout after eval ran, long stream"])
	evalSelection(t, redistest.NewContext(), redis, "host-a:80")
	require.Equal(t, otherLoad+1, redis.Sum(counterKey))
	require.Len(t, redis.PendingKeys(), 1)
}

type failingRedis struct{ *redistest.Client }

func (failingRedis) Eval(string, int, []interface{}, []interface{}, wrapper.RedisResponseCallback) error {
	return errors.New("bad argument")
}

func TestFailedDispatchLeavesNothingToRelease(t *testing.T) {
	redis := newRedis(t)
	ctx := redistest.NewContext()
	require.Error(t, utils.EvalSelection(ctx, failingRedis{redis}, selectLua, counterKey, nil, nil, nil))
	require.False(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	require.Equal(t, otherLoad, redis.Sum(counterKey))
}

func TestReleaseBeforeSelectionCancelsIt(t *testing.T) {
	redis := newRedis(t)
	redis.Use(redistest.Legs["abort before eval runs"])
	ctx := redistest.NewContext()
	evalSelection(t, ctx, redis, "host-a:80")
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	keys := redis.PendingKeys()
	require.Len(t, keys, 1)
	value, err := redis.Server.Get(keys[0])
	require.NoError(t, err)
	require.Equal(t, "cancelled", value)
	require.Equal(t, utils.CancelledSelectionTTLSeconds*time.Second, redis.Server.TTL(keys[0]))

	// The release script must not read a cancellation as a host.
	require.NoError(t, redis.Eval(utils.ReleasePendingSelectionLua, 2,
		[]interface{}{counterKey, keys[0]}, []interface{}{utils.CancelledSelectionTTLSeconds}, nil))
	require.Equal(t, otherLoad, redis.Sum(counterKey))
	require.Equal(t, keys, redis.PendingKeys())
}

// After a call timeout the release travels on a new connection, and the script
// may still be on its way on the old one.
func TestCancellationOutlivesADelayedSelection(t *testing.T) {
	redis := newRedis(t)
	redis.Use(redistest.Legs["timeout before eval runs"])
	ctx := redistest.NewContext()
	evalSelection(t, ctx, redis, "host-a:80")
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	redis.Server.FastForward(20 * time.Minute)
	redis.AfterStreamDone()
	require.Equal(t, otherLoad, redis.Sum(counterKey))
	require.Empty(t, redis.PendingKeys())
}

// A callback that got a host owns the increment, even if the reply is too short
// to use. It compensates once, and the end of the stream must not do it again.
func TestNoReleaseAfterTheCallbackCompensated(t *testing.T) {
	for name, reply := range map[string]resp.Value{
		"string":          resp.StringValue("host-a:80"),
		"truncated array": resp.ArrayValue([]resp.Value{resp.StringValue("host-a:80")}),
		"full array":      resp.ArrayValue([]resp.Value{resp.StringValue("host-a:80"), resp.IntegerValue(4)}),
	} {
		t.Run(name, func(t *testing.T) {
			redis := newRedis(t)
			redis.Use(func(_ *redistest.Client, run func() resp.Value, callback wrapper.RedisResponseCallback) func() {
				run()
				callback(reply)
				return nil
			})
			ctx := redistest.NewContext()
			require.NoError(t, utils.EvalSelection(ctx, redis, selectLua, counterKey, []interface{}{counterKey, "host-a:80"}, nil,
				func(resp.Value) { require.NoError(t, utils.CompensateCounter(redis, counterKey, "host-a:80")) }))
			require.False(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
			require.Equal(t, otherLoad, redis.Sum(counterKey))
			require.Empty(t, redis.PendingKeys())
		})
	}
}

// A host may have any name, including the cancellation value.
func TestHostNamedLikeACancellationIsReleased(t *testing.T) {
	redis := newRedis(t)
	redis.Use(redistest.Legs["abort, late reply"])
	ctx := redistest.NewContext()
	evalSelection(t, ctx, redis, "cancelled")
	require.Equal(t, otherLoad+1, redis.Sum(counterKey))
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	require.Equal(t, otherLoad, redis.Sum(counterKey))
	require.Empty(t, redis.PendingKeys())
}

// The counter may be gone when a long stream ends: the AdaptiveScore hash
// expires, and global_least_request drops hosts that left the cluster.
func TestReleaseDoesNotRecreateAnExpiredCounter(t *testing.T) {
	redis := newRedis(t)
	redis.Use(redistest.Legs["timeout after eval ran, long stream"])
	ctx := redistest.NewContext()
	evalSelection(t, ctx, redis, "host-a:80")
	redis.Server.Del(counterKey)
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	require.False(t, redis.Server.Exists(counterKey))
	require.Empty(t, redis.PendingKeys())
}
