package prefix_cache

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/internal/redistest"
	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/utils"
	"github.com/tidwall/resp"
)

const (
	testRoute   = "route-a"
	testCluster = "cluster-a"
)

var testHosts = []string{"10.0.0.1:80", "10.0.0.2:80"}

// TestStreamDoneReleasesPendingSelection checks that the request counters sum
// to 0 after every stream ended, in every order of the script, its reply and the
// end of the stream.
func TestStreamDoneReleasesPendingSelection(t *testing.T) {
	const requests = 10
	for name, leg := range redistest.Legs {
		t.Run(name, func(t *testing.T) {
			redis := redistest.New(t)
			redis.Use(leg)
			lb := PrefixCacheLoadBalancer{redisClient: redis, redisKeyTTL: 1800}
			counterKey := fmt.Sprintf(RedisKeyFormat, testRoute, testCluster)
			for i := 0; i < requests; i++ {
				ctx := redistest.NewContext()
				ctx.SetContext("routeName", testRoute)
				ctx.SetContext("clusterName", testCluster)
				keys := []interface{}{1800, counterKey, testHosts[0], testHosts[0], testHosts[1]}
				params := []interface{}{computeSHA1(fmt.Sprintf("user:request %d", i))}
				if err := utils.EvalSelection(ctx, redis, RedisLua, counterKey, keys, params, func(reply resp.Value) {
					ctx.SetContext("error", reply.Error() != nil)
					ctx.SetContext("host_selected", reply.String())
				}); err != nil {
					t.Fatalf("eval: %v", err)
				}
				lb.HandleHttpStreamDone(ctx)
				redis.AfterStreamDone()
			}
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
		pendingKey := counterKey + ":pending:test"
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
