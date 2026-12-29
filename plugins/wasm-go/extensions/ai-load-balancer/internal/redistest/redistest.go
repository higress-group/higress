// Package redistest runs the Redis commands of the load balancer tests on
// miniredis, so the selection scripts run as real Lua. It is imported by tests
// only.
package redistest

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/resp"
)

// Client implements the Redis calls the policies make. Each call runs at once
// on miniredis and its callback, if any, runs before the call returns. Any
// other wrapper.RedisClient method panics.
type Client struct {
	wrapper.RedisClient
	t      testing.TB
	Server *miniredis.Miniredis
	conn   net.Conn
	reader *resp.Reader
	leg    Leg
	late   func()
}

// Leg decides when Redis runs a selection script and what its callback gets.
// It returns what still happens after the stream has ended, or nil.
type Leg func(c *Client, run func() resp.Value, callback wrapper.RedisResponseCallback) (late func())

var errTimeout = resp.ErrorValue(errors.New("timeout"))

// Legs are the orders of events a selection must survive.
var Legs = map[string]Leg{
	"normal": func(_ *Client, run func() resp.Value, callback wrapper.RedisResponseCallback) func() {
		callback(run())
		return nil
	},
	"abort, late reply": func(_ *Client, run func() resp.Value, callback wrapper.RedisResponseCallback) func() {
		reply := run()
		return func() { callback(reply) }
	},
	"abort before eval runs": func(_ *Client, run func() resp.Value, callback wrapper.RedisResponseCallback) func() {
		return func() { callback(run()) }
	},
	"timeout after eval ran, long stream": func(c *Client, run func() resp.Value, callback wrapper.RedisResponseCallback) func() {
		run()
		callback(errTimeout)
		c.Server.FastForward(LongStream)
		return nil
	},
	"timeout before eval runs": func(_ *Client, run func() resp.Value, callback wrapper.RedisResponseCallback) func() {
		callback(errTimeout)
		return func() { run() }
	},
	"reply without a host": func(_ *Client, run func() resp.Value, callback wrapper.RedisResponseCallback) func() {
		run()
		callback(resp.ArrayValue(nil))
		return nil
	},
}

// LongStream is longer than any Redis timeout.
const LongStream = 2 * time.Hour

// Use makes the following selection scripts follow leg.
func (c *Client) Use(leg Leg) { c.leg = leg }

// AfterStreamDone runs what the leg left for after the end of the stream.
func (c *Client) AfterStreamDone() {
	if late := c.late; late != nil {
		c.late = nil
		late()
	}
}

func New(t testing.TB) *Client {
	t.Helper()
	server := miniredis.RunT(t)
	conn, err := net.Dial("tcp", server.Addr())
	if err != nil {
		t.Fatalf("cannot connect to miniredis: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	log.SetPluginLog(discardLog{})
	return &Client{t: t, Server: server, conn: conn, reader: resp.NewReader(bufio.NewReader(conn))}
}

// Do sends a raw RESP query, such as one the plugin dispatched, and returns the raw reply.
func (c *Client) Do(query []byte) []byte {
	c.t.Helper()
	if _, err := c.conn.Write(query); err != nil {
		c.t.Fatalf("cannot write to miniredis: %v", err)
	}
	value, _, err := c.reader.ReadValue()
	if err != nil {
		c.t.Fatalf("cannot read from miniredis: %v", err)
	}
	raw, err := value.MarshalRESP()
	if err != nil {
		c.t.Fatalf("cannot encode the miniredis reply: %v", err)
	}
	return raw
}

func (c *Client) call(callback wrapper.RedisResponseCallback, args ...interface{}) error {
	values := make([]resp.Value, 0, len(args))
	for _, arg := range args {
		values = append(values, resp.StringValue(fmt.Sprint(arg)))
	}
	query, err := resp.ArrayValue(values).MarshalRESP()
	if err != nil {
		return err
	}
	reply, _, err := resp.NewReader(strings.NewReader(string(c.Do(query)))).ReadValue()
	if err != nil {
		return err
	}
	if callback != nil {
		callback(reply)
	}
	return nil
}

func (c *Client) Ready() bool { return true }

func (c *Client) Eval(script string, numkeys int, keys, args []interface{}, callback wrapper.RedisResponseCallback) error {
	params := append([]interface{}{"EVAL", script, numkeys}, keys...)
	params = append(params, args...)
	if callback == nil || c.leg == nil {
		return c.call(callback, params...)
	}
	run := func() (reply resp.Value) {
		if err := c.call(func(v resp.Value) { reply = v }, params...); err != nil {
			c.t.Fatalf("EVAL: %v", err)
		}
		return reply
	}
	c.late = c.leg(c, run, callback)
	return nil
}

func (c *Client) Del(key string, callback wrapper.RedisResponseCallback) error {
	return c.call(callback, "DEL", key)
}

func (c *Client) HIncrBy(key, field string, delta int, callback wrapper.RedisResponseCallback) error {
	return c.call(callback, "HINCRBY", key, field, delta)
}

// Sum returns the sum of all counters in the hash key.
func (c *Client) Sum(key string) int {
	c.t.Helper()
	if !c.Server.Exists(key) {
		return 0
	}
	fields, err := c.Server.HKeys(key)
	if err != nil {
		c.t.Fatalf("HKEYS %s: %v", key, err)
	}
	sum := 0
	for _, field := range fields {
		n, err := strconv.Atoi(c.Server.HGet(key, field))
		if err != nil {
			c.t.Fatalf("HGET %s %s: %v", key, field, err)
		}
		sum += n
	}
	return sum
}

// PendingKeys returns the pending selection keys still in Redis.
func (c *Client) PendingKeys() []string {
	var pending []string
	for _, key := range c.Server.Keys() {
		if strings.Contains(key, ":pending:") {
			pending = append(pending, key)
		}
	}
	return pending
}

// Context is the part of wrapper.HttpContext the policies use in the tests:
// SetContext and GetContext. Any other method panics.
type Context struct {
	wrapper.HttpContext
	values map[string]interface{}
}

func NewContext() *Context {
	return &Context{values: map[string]interface{}{}}
}

func (c *Context) SetContext(key string, value interface{}) { c.values[key] = value }
func (c *Context) GetContext(key string) interface{}        { return c.values[key] }

// discardLog drops plugin logs, for policies called outside the wasm host.
type discardLog struct{}

func (discardLog) Trace(string)                     {}
func (discardLog) Tracef(string, ...interface{})    {}
func (discardLog) Debug(string)                     {}
func (discardLog) Debugf(string, ...interface{})    {}
func (discardLog) Info(string)                      {}
func (discardLog) Infof(string, ...interface{})     {}
func (discardLog) Warn(string)                      {}
func (discardLog) Warnf(string, ...interface{})     {}
func (discardLog) Error(string)                     {}
func (discardLog) Errorf(string, ...interface{})    {}
func (discardLog) Critical(string)                  {}
func (discardLog) Criticalf(string, ...interface{}) {}
func (discardLog) ResetID(string)                   {}
