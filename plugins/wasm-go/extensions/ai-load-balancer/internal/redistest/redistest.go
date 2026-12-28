// Package redistest runs the Redis commands of the load balancer tests on
// miniredis, so the selection scripts run as real Lua. It is imported by tests
// only.
package redistest

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"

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
	return c.call(callback, append(params, args...)...)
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
