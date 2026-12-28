package prefix_cache

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/internal/redistest"
	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/utils"
	"github.com/tidwall/resp"
)

const (
	testRoute   = "route-a"
	testCluster = "cluster-a"
)

var testHosts = []string{"10.0.0.1:80", "10.0.0.2:80"}

// selectOnRedis runs the selection script on Redis the way HandleHttpRequestBody
// dispatches it, and returns the host the script selected.
func selectOnRedis(t *testing.T, redis *redistest.Client, pendingKey string, request int) string {
	t.Helper()
	keys := []interface{}{1800, fmt.Sprintf(RedisKeyFormat, testRoute, testCluster), testHosts[0]}
	for _, h := range testHosts {
		keys = append(keys, h)
	}
	args := []interface{}{pendingKey, utils.PendingSelectionTTLSeconds, computeSHA1(fmt.Sprintf("user:request %d", request))}
	selected := ""
	if err := redis.Eval(RedisLua, len(keys), keys, args, func(v resp.Value) {
		selected = v.String()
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
			lb := PrefixCacheLoadBalancer{redisClient: redis, redisKeyTTL: 1800}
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
					selected := selectOnRedis(t, redis, pendingKey, i)
					utils.FinishPendingSelection(ctx, redis, counterKey, resp.StringValue(selected))
					ctx.SetContext("host_selected", selected)
					lb.HandleHttpStreamDone(ctx)
				case "abort during eval":
					selectOnRedis(t, redis, pendingKey, i)
					if ttl := redis.Server.TTL(pendingKey); ttl <= 0 || ttl > utils.PendingSelectionTTLSeconds*time.Second {
						t.Errorf("pending key TTL %v, want within %ds", ttl, utils.PendingSelectionTTLSeconds)
					}
					lb.HandleHttpStreamDone(ctx)
				case "abort before eval runs":
					lb.HandleHttpStreamDone(ctx)
					if selected := selectOnRedis(t, redis, pendingKey, i); selected != "" {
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

// TestPrefixKeysStartAfterThePendingArguments checks that the pending key and
// its TTL, which come first in ARGV, are not hashed into the prefix keys.
func TestPrefixKeysStartAfterThePendingArguments(t *testing.T) {
	redis := redistest.New(t)
	counterKey := fmt.Sprintf(RedisKeyFormat, testRoute, testCluster)
	first, second := computeSHA1("a"), computeSHA1("b")
	chained := ""
	for i := range first {
		x, _ := strconv.ParseUint(first[i:i+1], 16, 8)
		y, _ := strconv.ParseUint(second[i:i+1], 16, 8)
		chained += strconv.FormatUint(x^y, 16)
	}
	chained = strings.ToUpper(chained)
	run := func(defaultHost string, params ...interface{}) string {
		keys := []interface{}{1800, counterKey, defaultHost, testHosts[0], testHosts[1]}
		pendingKey := utils.NewPendingSelectionKey(counterKey)
		args := append([]interface{}{pendingKey, utils.PendingSelectionTTLSeconds}, params...)
		selected := ""
		if err := redis.Eval(RedisLua, len(keys), keys, args, func(v resp.Value) { selected = v.String() }); err != nil {
			t.Fatalf("eval: %v", err)
		}
		redis.Server.Del(pendingKey)
		return selected
	}

	host := run(testHosts[0], first, second)
	for _, key := range []string{first, chained} {
		if got, err := redis.Server.Get(key); err != nil || got != host {
			t.Fatalf("prefix key %s: got %q (%v), want %q; keys %v", key, got, err, host, redis.Server.Keys())
		}
	}
	if got := len(redis.Server.Keys()); got != 3 {
		t.Fatalf("want the counter hash and 2 prefix keys, got %v", redis.Server.Keys())
	}
	// The other host is now the default and has no requests, so only the prefix
	// can select the first host again.
	if got := run(testHosts[1], first, second); got != host {
		t.Fatalf("a cached prefix must select %q again, got %q", host, got)
	}
}
