package global_least_request

import (
	"fmt"
	"testing"
	"time"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/internal/redistest"
	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/utils"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/resp"
)

type incrCall struct {
	key   string
	field string
	delta int
}

type fakeCounter struct {
	calls []incrCall
}

func (f *fakeCounter) HIncrBy(key, field string, delta int, _ wrapper.RedisResponseCallback) error {
	f.calls = append(f.calls, incrCall{key: key, field: field, delta: delta})
	return nil
}

func TestCompensationHostFromReply(t *testing.T) {
	cases := []struct {
		name string
		// reply is what the Lua script left behind after it had already
		// incremented the host it selected.
		reply []resp.Value
		want  string
	}{
		{
			name:  "empty reply names no host",
			reply: nil,
			want:  "",
		},
		{
			name:  "truncated reply still names the incremented host",
			reply: []resp.Value{resp.StringValue("10.0.0.1:80")},
			want:  "10.0.0.1:80",
		},
		{
			name:  "complete reply names the same host",
			reply: []resp.Value{resp.StringValue("10.0.0.2:80"), resp.IntegerValue(3)},
			want:  "10.0.0.2:80",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := compensationHostFromReply(tc.reply); got != tc.want {
				t.Fatalf("compensationHostFromReply(%+v) = %q, want %q", tc.reply, got, tc.want)
			}
		})
	}
}

// The malformed-reply branch derives the host from the truncated reply and hands
// it to the shared helper; together they must undo exactly one increment.
func TestTruncatedReplyCompensatesExactlyOnce(t *testing.T) {
	client := &fakeCounter{}
	reply := []resp.Value{resp.StringValue("10.0.0.1:80")}

	err := utils.CompensateCounter(client, "higress:global_least_request_table:route:cluster",
		compensationHostFromReply(reply))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(client.calls) != 1 {
		t.Fatalf("expected exactly one compensation, got %d: %+v", len(client.calls), client.calls)
	}
	got := client.calls[0]
	if got.key != "higress:global_least_request_table:route:cluster" ||
		got.field != "10.0.0.1:80" || got.delta != -1 {
		t.Fatalf("unexpected compensation call: %+v", got)
	}
}

// Nothing was incremented for a host that the reply does not name, so the branch
// must not issue a blind decrement.
func TestEmptyReplyCompensatesNothing(t *testing.T) {
	client := &fakeCounter{}

	err := utils.CompensateCounter(client, "key", compensationHostFromReply(nil))
	if err == nil {
		t.Fatal("expected an error when the reply names no host")
	}

	if len(client.calls) != 0 {
		t.Fatalf("expected no compensation when the reply names no host, got %+v", client.calls)
	}
}

const (
	testRoute   = "route-a"
	testCluster = "cluster-a"
)

var testHosts = []string{"10.0.0.1:80", "10.0.0.2:80"}

// selectOnRedis runs the selection script on Redis the way HandleHttpRequestBody
// dispatches it, and returns the host the script selected.
func selectOnRedis(t *testing.T, redis *redistest.Client, pendingKey string) string {
	t.Helper()
	keys := []interface{}{
		time.Now().UnixMicro(),
		fmt.Sprintf(RedisKeyFormat, testRoute, testCluster),
		fmt.Sprintf(RedisLastCleanKeyFormat, testRoute, testCluster),
		3600,
		testHosts[0],
		len(testHosts),
		"0",
	}
	for _, h := range testHosts {
		keys = append(keys, h)
	}
	args := []interface{}{pendingKey, utils.PendingSelectionTTLSeconds}
	selected := ""
	if err := redis.Eval(RedisLua, len(keys), keys, args, func(v resp.Value) {
		if a := v.Array(); len(a) > 0 {
			selected = a[0].String()
		}
	}); err != nil {
		t.Fatalf("eval: %v", err)
	}
	return selected
}

// TestStreamDoneReleasesPendingSelection checks that the request counters sum
// to 0 after every stream ended, whether or not the selection callback ran.
func TestStreamDoneReleasesPendingSelection(t *testing.T) {
	const requests = 10
	for _, leg := range []string{"normal", "abort during eval", "abort before eval runs"} {
		t.Run(leg, func(t *testing.T) {
			redis := redistest.New(t)
			lb := GlobalLeastRequestLoadBalancer{redisClient: redis}
			counterKey := fmt.Sprintf(RedisKeyFormat, testRoute, testCluster)
			for i := 0; i < requests; i++ {
				ctx := redistest.NewContext()
				ctx.SetContext("routeName", testRoute)
				ctx.SetContext("clusterName", testCluster)
				pendingKey := utils.NewPendingSelectionKey(counterKey)
				utils.MarkSelectionPending(ctx, pendingKey)
				switch leg {
				case "normal":
					// What the Eval callback does on success.
					selected := selectOnRedis(t, redis, pendingKey)
					utils.FinishPendingSelection(ctx, redis, counterKey, resp.StringValue(selected))
					ctx.SetContext("host_selected", selected)
					lb.HandleHttpStreamDone(ctx)
				case "abort during eval":
					selectOnRedis(t, redis, pendingKey)
					if ttl := redis.Server.TTL(pendingKey); ttl <= 0 || ttl > utils.PendingSelectionTTLSeconds*time.Second {
						t.Errorf("pending key TTL %v, want within %ds", ttl, utils.PendingSelectionTTLSeconds)
					}
					lb.HandleHttpStreamDone(ctx)
				case "abort before eval runs":
					lb.HandleHttpStreamDone(ctx)
					if selected := selectOnRedis(t, redis, pendingKey); selected != "" {
						t.Errorf("a released selection must not select a host, got %q", selected)
					}
				}
			}
			t.Logf("requests=%d redis_count_sum=%d", requests, redis.Sum(counterKey))
			if sum := redis.Sum(counterKey); sum != 0 {
				t.Fatalf("request counters must sum to 0 after every stream ended, got %d", sum)
			}
			if keys := redis.PendingKeys(); len(keys) != 0 {
				t.Fatalf("pending selection keys left in Redis: %v", keys)
			}
		})
	}
}
