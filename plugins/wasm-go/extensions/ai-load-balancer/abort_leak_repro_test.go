package main

// Reproducer for #5593. Without the fix, the AdaptiveScore global in-flight
// counter leaks +1 in Redis for every request whose stream ends while the
// selection Eval is still pending.
// The plugin's real Lua script runs on miniredis; the plugin runs in the
// wasm-go test host.

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/resp"
)

// execOnRedis sends the plugin's raw RESP query to miniredis and returns the raw reply.
func execOnRedis(t *testing.T, conn net.Conn, rd *resp.Reader, query []byte) []byte {
	t.Helper()
	_, err := conn.Write(query)
	require.NoError(t, err)
	v, _, err := rd.ReadValue()
	require.NoError(t, err)
	out, err := v.MarshalRESP()
	require.NoError(t, err)
	return out
}

func redisSum(t *testing.T, m *miniredis.Miniredis, key string) int {
	t.Helper()
	if !m.Exists(key) {
		return 0
	}
	sum := 0
	fields, err := m.HKeys(key)
	require.NoError(t, err)
	for _, f := range fields {
		n, err := strconv.Atoi(m.HGet(key, f))
		require.NoError(t, err)
		sum += n
	}
	return sum
}

func runLeg(t *testing.T, n int, abort bool, deliverLate bool) (redisTotal, localTotal, decrements int) {
	m := miniredis.RunT(t)
	conn, err := net.Dial("tcp", m.Addr())
	require.NoError(t, err)
	defer conn.Close()
	rd := resp.NewReader(bufio.NewReader(conn))

	var res struct {
		redis, local, decr int
	}
	test.RunGoTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(adaptiveScoreGlobalInflightConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)
		require.NoError(t, host.SetRouteName("route-a"))
		lb := loadGlobalInflightLB(t, host)
		key := fmt.Sprintf("%s:%s:%s", lb.GlobalInflightKeyPrefix, "route-a", lb.Mode)

		for i := 0; i < n; i++ {
			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/v1/chat/completions"},
				{":method", "POST"},
			})
			require.Equal(t, types.HeaderStopAllIterationAndWatermark, action)
			calls := host.GetRedisCalloutAttributes()
			require.Len(t, calls, 1)
			selection := bytes.Clone(calls[0].Query)
			// Redis runs the EVAL as soon as it is sent.
			reply := execOnRedis(t, conn, rd, selection)

			if abort {
				// Client leaves before the reply arrives: stream done first.
				host.CompleteHttp()
				if deliverLate {
					host.CallOnRedisCall(0, reply)
				}
			} else {
				host.CallOnRedisCall(0, reply)
				host.CallOnHttpResponseHeaders([][2]string{{":status", "200"}})
				host.CallOnHttpStreamingResponseBody([]byte("chunk"), true)
				host.CompleteHttp()
			}
			// Every other command the plugin sent goes to Redis too. The selection
			// EVAL already ran and is not sent again.
			for _, c := range host.GetRedisCalloutAttributes() {
				v, _, err := resp.NewReader(bytes.NewReader(c.Query)).ReadValue()
				require.NoError(t, err)
				if bytes.Equal(c.Query, selection) {
					continue
				}
				if cmd := strings.ToUpper(v.Array()[0].String()); cmd == "HINCRBY" || cmd == "EVAL" {
					res.decr++
				}
				r := execOnRedis(t, conn, rd, c.Query)
				host.CallOnRedisCall(0, r)
			}
		}
		res.redis = redisSum(t, m, key)
		_, res.local = selectedService(lb)
		t.Logf("key=%s fields=%v", key, func() map[string]string {
			out := map[string]string{}
			if m.Exists(key) {
				fields, _ := m.HKeys(key)
				for _, f := range fields {
					out[f] = m.HGet(key, f)
				}
			}
			return out
		}())
	})
	return res.redis, res.local, res.decr
}

func TestAbortDuringEvalLeaksGlobalInflight(t *testing.T) {
	const n = 10
	r, l, d := runLeg(t, n, false, false)
	t.Logf("RESULT control      : requests=%d redis_inflight_sum=%d local_ongoing_sum=%d decrements_sent=%d", n, r, l, d)
	r1, l1, d1 := runLeg(t, n, true, true)
	t.Logf("RESULT abort,late   : requests=%d redis_inflight_sum=%d local_ongoing_sum=%d decrements_sent=%d", n, r1, l1, d1)
	r2, l2, d2 := runLeg(t, n, true, false)
	t.Logf("RESULT abort,cancel : requests=%d redis_inflight_sum=%d local_ongoing_sum=%d decrements_sent=%d", n, r2, l2, d2)
	require.Zero(t, r, "control leg")
	require.Zero(t, r1, "the stream ended before the reply arrived")
	require.Zero(t, r2, "the stream ended and the reply never arrived")
}
