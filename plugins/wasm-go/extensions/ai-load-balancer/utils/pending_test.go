package utils_test

import (
	"errors"
	"testing"
	"time"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/internal/redistest"
	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/utils"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/resp"
)

const (
	counterKey = "counters"
	otherLoad  = 3 // requests of other streams on the same host
)

func newPending(t *testing.T) (*redistest.Client, *redistest.Context, string) {
	redis := redistest.New(t)
	redis.Server.HSet(counterKey, "host-a:80", "3")
	ctx := redistest.NewContext()
	pendingKey := utils.NewPendingSelectionKey(counterKey)
	utils.MarkSelectionPending(ctx, pendingKey)
	return redis, ctx, pendingKey
}

// choose does what a selection script does after its increment.
func choose(redis *redistest.Client, pendingKey string) {
	redis.Server.HIncrBy(counterKey, "host-a:80", 1)
	redis.Server.Set(pendingKey, "selected:host-a:80")
}

func TestStreamDoneAfterHandOverReleasesNothing(t *testing.T) {
	redis, ctx, pendingKey := newPending(t)
	choose(redis, pendingKey)
	require.True(t, utils.FinishPendingSelection(ctx, redis, resp.StringValue("host-a:80")))
	require.False(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	require.Equal(t, otherLoad+1, redis.Sum(counterKey), "the callback owns the increment")
	require.Empty(t, redis.PendingKeys())
}

func TestCallbackAfterReleaseMustNotContinue(t *testing.T) {
	for name, reply := range map[string]resp.Value{
		"reply": resp.StringValue("host-a:80"),
		"error": resp.ErrorValue(errors.New("timeout")),
	} {
		t.Run(name, func(t *testing.T) {
			redis, ctx, pendingKey := newPending(t)
			choose(redis, pendingKey)
			require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
			require.False(t, utils.FinishPendingSelection(ctx, redis, reply))
			require.Equal(t, otherLoad, redis.Sum(counterKey))
		})
	}
}

// After a call timeout Envoy closes the Redis connection. A release sent from
// the callback would use that connection and be lost, so it waits for the end of
// the stream.
func TestErrorReplyReleasesAtStreamDone(t *testing.T) {
	redis, ctx, pendingKey := newPending(t)
	choose(redis, pendingKey)
	require.True(t, utils.FinishPendingSelection(ctx, redis, resp.ErrorValue(errors.New("timeout"))))
	require.Equal(t, otherLoad+1, redis.Sum(counterKey), "the callback must not send the release")
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	require.Equal(t, otherLoad, redis.Sum(counterKey))
	require.False(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
}

func TestReleaseBeforeSelectionCancelsIt(t *testing.T) {
	redis, ctx, pendingKey := newPending(t)
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	require.Equal(t, otherLoad, redis.Sum(counterKey))
	value, err := redis.Server.Get(pendingKey)
	require.NoError(t, err)
	require.Equal(t, "cancelled", value)
	require.Equal(t, utils.CancelledSelectionTTLSeconds*time.Second, redis.Server.TTL(pendingKey))
}

// A host may have any name, including the cancellation value.
func TestHostNamedLikeACancellationIsReleased(t *testing.T) {
	redis, ctx, pendingKey := newPending(t)
	redis.Server.HIncrBy(counterKey, "cancelled", 1)
	redis.Server.Set(pendingKey, "selected:cancelled")
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	require.Equal(t, otherLoad, redis.Sum(counterKey))
	require.Empty(t, redis.PendingKeys())
}

// The release script must not read a cancellation as a host.
func TestSecondReleaseLeavesTheCancellation(t *testing.T) {
	redis, ctx, pendingKey := newPending(t)
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	utils.MarkSelectionPending(ctx, pendingKey)
	require.True(t, utils.ReleasePendingSelection(ctx, redis, counterKey))
	require.Equal(t, otherLoad, redis.Sum(counterKey))
	require.Equal(t, []string{pendingKey}, redis.PendingKeys())
}
