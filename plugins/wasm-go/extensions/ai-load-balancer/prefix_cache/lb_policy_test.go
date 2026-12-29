package prefix_cache

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	lua "github.com/yuin/gopher-lua"
)

type fakeRedis struct {
	kv   map[string]string
	ttl  map[string]int
	hset map[string]map[string]int
}

func newFakeRedis() *fakeRedis {
	return &fakeRedis{
		kv:   make(map[string]string),
		ttl:  make(map[string]int),
		hset: make(map[string]map[string]int),
	}
}

func evalPrefixCacheLua(t *testing.T, r *fakeRedis, keys []string, argv []string) string {
	t.Helper()

	L := lua.NewState()
	defer L.Close()

	keysTbl := L.NewTable()
	for i, k := range keys {
		keysTbl.RawSetInt(i+1, lua.LString(k))
	}
	L.SetGlobal("KEYS", keysTbl)

	// The script reads the pending key and its TTL first, then the prefixes.
	argv = append([]string{"pending-key", "600"}, argv...)
	argvTbl := L.NewTable()
	for i, a := range argv {
		argvTbl.RawSetInt(i+1, lua.LString(a))
	}
	L.SetGlobal("ARGV", argvTbl)

	redisTbl := L.NewTable()
	L.SetField(redisTbl, "call", L.NewFunction(func(L *lua.LState) int {
		cmd := strings.ToUpper(L.CheckString(1))
		switch cmd {
		case "EXISTS":
			if _, ok := r.kv[L.CheckString(2)]; ok {
				L.Push(lua.LNumber(1))
			} else {
				L.Push(lua.LNumber(0))
			}
			return 1
		case "GET":
			if v, ok := r.kv[L.CheckString(2)]; ok {
				L.Push(lua.LString(v))
			} else {
				L.Push(lua.LFalse)
			}
			return 1
		case "SET":
			r.kv[L.CheckString(2)] = L.CheckString(3)
			L.Push(lua.LString("OK"))
			return 1
		case "EXPIRE":
			sec, err := strconv.Atoi(L.CheckString(3))
			require.NoError(t, err)
			r.ttl[L.CheckString(2)] = sec
			L.Push(lua.LNumber(1))
			return 1
		case "HEXISTS":
			hk, field := L.CheckString(2), L.CheckString(3)
			if m, ok := r.hset[hk]; ok {
				if _, exists := m[field]; exists {
					L.Push(lua.LNumber(1))
					return 1
				}
			}
			L.Push(lua.LNumber(0))
			return 1
		case "HGET":
			hk, field := L.CheckString(2), L.CheckString(3)
			if m, ok := r.hset[hk]; ok {
				if val, exists := m[field]; exists {
					L.Push(lua.LString(strconv.Itoa(val)))
					return 1
				}
			}
			L.Push(lua.LFalse)
			return 1
		case "HINCRBY":
			hk, field := L.CheckString(2), L.CheckString(3)
			delta := L.CheckInt(4)
			if r.hset[hk] == nil {
				r.hset[hk] = make(map[string]int)
			}
			r.hset[hk][field] += delta
			L.Push(lua.LNumber(r.hset[hk][field]))
			return 1
		default:
			t.Fatalf("unsupported redis command: %s", cmd)
			return 0
		}
	}))
	L.SetGlobal("redis", redisTbl)

	require.NoError(t, L.DoString(RedisLua))
	return L.Get(-1).String()
}

func TestPrefixCacheLua_UnhealthyRootHealsAndPreservesTree(t *testing.T) {
	const (
		shaA    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" // 0xAA
		shaB    = "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB" // 0xBB
		shaC    = "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC" // 0xCC
		shaAB   = "1111111111111111111111111111111111111111" // 0xAA ^ 0xBB
		shaABC  = "DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD" // 0x11 ^ 0xCC
		shaZero = "0000000000000000000000000000000000000000"
		hsetKey = "higress:global_least_request_table:r1:c1"
	)

	r := newFakeRedis()
	r.kv[shaA] = "dead-pod:80"

	// Request 1: root points to a dead host; fallback selects pod1:80 and must
	// heal shaA and write shaAB without self-XORing into shaZero or raw shaB.
	target1 := evalPrefixCacheLua(t, r,
		[]string{"1800", hsetKey, "pod1:80", "pod1:80"},
		[]string{shaA, shaB},
	)
	require.Equal(t, "pod1:80", target1)
	require.Equal(t, "pod1:80", r.kv[shaA], "root key should be overwritten with healthy host")
	require.Equal(t, "pod1:80", r.kv[shaAB], "second-level key should be A^B")
	require.NotContains(t, r.kv, shaZero, "must not write self-XOR all-zero key")
	require.NotContains(t, r.kv, shaB, "must not drop prefix A and write raw B")

	// Request 2: follow-up turn [A, B, C] with default_target=pod2:80 must hit
	// the healed prefix on pod1:80 and extend the tree with A^B^C.
	target2 := evalPrefixCacheLua(t, r,
		[]string{"1800", hsetKey, "pod2:80", "pod1:80", "pod2:80"},
		[]string{shaA, shaB, shaC},
	)
	require.Equal(t, "pod1:80", target2)
	require.Equal(t, "pod1:80", r.kv[shaABC])
	require.Equal(t, 1800, r.ttl[shaA])
	require.Equal(t, 1800, r.ttl[shaAB])
	require.Equal(t, 1800, r.ttl[shaABC])
}

func TestPrefixCacheLua_UnhealthyMidNodeHealsSubtree(t *testing.T) {
	const (
		shaA    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" // 0xAA
		shaB    = "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB" // 0xBB
		shaC    = "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC" // 0xCC
		shaAB   = "1111111111111111111111111111111111111111" // 0xAA ^ 0xBB
		shaABC  = "DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD" // 0x11 ^ 0xCC
		shaAC   = "6666666666666666666666666666666666666666" // 0xAA ^ 0xCC (corrupted key)
		hsetKey = "higress:global_least_request_table:r1:c1"
	)

	r := newFakeRedis()
	r.kv[shaA] = "pod1:80"
	r.kv[shaAB] = "dead-pod:80"

	target := evalPrefixCacheLua(t, r,
		[]string{"1800", hsetKey, "pod2:80", "pod1:80", "pod2:80"},
		[]string{shaA, shaB, shaC},
	)
	require.Equal(t, "pod1:80", target)
	require.Equal(t, "pod1:80", r.kv[shaA])
	require.Equal(t, "pod1:80", r.kv[shaAB], "unhealthy mid-tree node A^B should be healed")
	require.Equal(t, "pod1:80", r.kv[shaABC], "deeper node should be A^B^C")
	require.NotContains(t, r.kv, shaAC, "must not cancel out B and write corrupted A^C")
}

func TestPrefixCacheLua_LeastRequestSelectsIdleHostNotInHash(t *testing.T) {
	const (
		shaA    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		hsetKey = "higress:global_least_request_table:r1:c1"
	)

	r := newFakeRedis()
	r.hset[hsetKey] = map[string]int{
		"busy-pod:80": 50,
	}
	// idle-pod:80 is healthy but absent from hsetKey (0 inflight requests).
	target := evalPrefixCacheLua(t, r,
		[]string{"1800", hsetKey, "busy-pod:80", "busy-pod:80", "idle-pod:80"},
		[]string{shaA},
	)
	require.Equal(t, "idle-pod:80", target)
	require.Equal(t, 1, r.hset[hsetKey]["idle-pod:80"])
	require.Equal(t, 50, r.hset[hsetKey]["busy-pod:80"])
}

func TestPrefixCacheLua_LeastRequestSelectsMinimumInHash(t *testing.T) {
	const (
		shaA    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		hsetKey = "higress:global_least_request_table:r1:c1"
	)

	r := newFakeRedis()
	r.hset[hsetKey] = map[string]int{
		"pod1:80": 10,
		"pod2:80": 2,
		"pod3:80": 8,
	}

	target := evalPrefixCacheLua(t, r,
		[]string{"1800", hsetKey, "pod1:80", "pod1:80", "pod2:80", "pod3:80"},
		[]string{shaA},
	)
	require.Equal(t, "pod2:80", target)
	require.Equal(t, 3, r.hset[hsetKey]["pod2:80"])
}
