package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/resp"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer/internal/redistest"
)

type abortLeg int

const (
	// The reply arrives, then the response, then the stream ends.
	legNormal abortLeg = iota
	// The stream ends while the selection Eval is pending; the reply arrives later.
	legAbortLateReply
	// The stream ends while the selection Eval is pending; the reply never arrives.
	legAbortNoReply
	// The stream ends before Redis has run the selection Eval.
	legAbortBeforeEval
	// The Eval times out after Redis ran it; the stream then ends normally.
	legTimeoutAfterEval
	// The Eval times out before Redis runs it; the stream then ends normally.
	legTimeoutBeforeEval
	// Redis runs the Eval, but the reply names no host.
	legReplyWithoutHost
)

// TestGlobalInflightReleasedWhenStreamEndsDuringEval runs the plugin's own
// selection script on miniredis and checks that the AdaptiveScore global
// in-flight hash sums to 0 once every stream has ended.
func TestGlobalInflightReleasedWhenStreamEndsDuringEval(t *testing.T) {
	const requests = 10
	legs := []struct {
		name string
		leg  abortLeg
	}{
		{"normal", legNormal},
		{"abort, late reply", legAbortLateReply},
		{"abort, no reply", legAbortNoReply},
		{"abort before eval runs", legAbortBeforeEval},
		{"timeout after eval ran", legTimeoutAfterEval},
		{"timeout before eval runs", legTimeoutBeforeEval},
		{"reply without a host", legReplyWithoutHost},
	}
	for _, tc := range legs {
		t.Run(tc.name, func(t *testing.T) {
			redis := redistest.New(t)
			test.RunGoTest(t, func(t *testing.T) {
				host, status := test.NewTestHost(adaptiveScoreGlobalInflightConfig)
				defer host.Reset()
				require.Equal(t, types.OnPluginStartStatusOK, status)
				require.NoError(t, host.SetRouteName("route-a"))
				lb := loadGlobalInflightLB(t, host)
				key := fmt.Sprintf("%s:%s:%s", lb.GlobalInflightKeyPrefix, "route-a", lb.Mode)

				decrements := 0
				for i := 0; i < requests; i++ {
					decrements += runGlobalInflightRequest(t, host, redis, tc.leg)
				}

				t.Logf("requests=%d redis_inflight_sum=%d decrements=%d", requests, redis.Sum(key), decrements)
				require.Zero(t, redis.Sum(key), "the global in-flight hash must sum to 0 after every stream ended")
				require.Empty(t, redis.PendingKeys(), "no pending selection may stay in Redis")
				_, ongoing := selectedService(lb)
				require.Zero(t, ongoing)
			})
		})
	}
}

// runGlobalInflightRequest runs one request and returns how many decrements
// (HINCRBY -1 or a pending release) the plugin sent.
func runGlobalInflightRequest(t *testing.T, host test.TestHost, redis *redistest.Client, leg abortLeg) int {
	action := host.CallOnHttpRequestHeaders([][2]string{
		{":authority", "example.com"},
		{":path", "/v1/chat/completions"},
		{":method", "POST"},
	})
	require.Equal(t, types.HeaderStopAllIterationAndWatermark, action)
	calls := host.GetRedisCalloutAttributes()
	require.Len(t, calls, 1)
	selection := calls[0]
	sent := map[uint32]bool{selection.CalloutID: true}

	decrements := 0
	switch leg {
	case legNormal:
		host.CallOnRedisCall(0, redis.Do(selection.Query))
		host.CallOnHttpResponseHeaders([][2]string{{":status", "200"}})
		host.CallOnHttpStreamingResponseBody([]byte("chunk"), true)
		host.CompleteHttp()
		var commands []string
		for _, call := range host.GetRedisCalloutAttributes() {
			if !sent[call.CalloutID] {
				value, _, err := resp.NewReader(strings.NewReader(string(call.Query))).ReadValue()
				require.NoError(t, err)
				commands = append(commands, strings.ToUpper(value.Array()[0].String()))
			}
		}
		require.ElementsMatch(t, []string{"DEL", "HINCRBY"}, commands)
		decrements = forwardRedisCalls(t, host, redis, sent)
	case legAbortLateReply, legAbortNoReply:
		reply := redis.Do(selection.Query)
		host.CompleteHttp()
		decrements = forwardRedisCalls(t, host, redis, sent)
		if leg == legAbortLateReply {
			host.CallOnRedisCall(0, reply)
			decrements += forwardRedisCalls(t, host, redis, sent)
		}
	case legAbortBeforeEval:
		host.CompleteHttp()
		decrements = forwardRedisCalls(t, host, redis, sent)
		redis.Do(selection.Query)
	case legTimeoutAfterEval, legTimeoutBeforeEval, legReplyWithoutHost:
		if leg != legTimeoutBeforeEval {
			redis.Do(selection.Query)
		}
		if leg == legReplyWithoutHost {
			host.CallOnRedisCall(0, []byte("*0\r\n"))
		} else {
			host.CallOnRedisCall(1, nil)
			// The stream outlives every Redis timeout. The counter hash lives longer.
			redis.Server.FastForward(20 * time.Minute)
		}
		host.CallOnHttpResponseHeaders([][2]string{{":status", "200"}})
		host.CallOnHttpStreamingResponseBody([]byte("chunk"), true)
		host.CompleteHttp()
		decrements = forwardRedisCalls(t, host, redis, sent)
		if leg == legTimeoutBeforeEval {
			redis.Do(selection.Query)
		}
	}
	return decrements
}

// forwardRedisCalls sends the plugin's new Redis calls to miniredis.
func forwardRedisCalls(t *testing.T, host test.TestHost, redis *redistest.Client, sent map[uint32]bool) int {
	decrements := 0
	for _, call := range host.GetRedisCalloutAttributes() {
		if sent[call.CalloutID] {
			continue
		}
		sent[call.CalloutID] = true
		value, _, err := resp.NewReader(strings.NewReader(string(call.Query))).ReadValue()
		require.NoError(t, err)
		args := value.Array()
		switch strings.ToUpper(args[0].String()) {
		case "HINCRBY":
			if args[3].Integer() < 0 {
				decrements++
			}
		case "EVAL":
			decrements++
		}
		redis.Do(call.Query)
	}
	return decrements
}
