package milvusclient

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDialDeadline(t *testing.T) {
	// A listener with no gRPC server never finishes the handshake.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	start := time.Now()
	_, err = dial(client.Config{Address: l.Addr().String()}, 150*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
		t.Fatalf("dial took %v, error %v", time.Since(start), err)
	}
}

func TestConnectionOutlivesDial(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	server := grpc.NewServer()
	go func() { _ = server.Serve(l) }()
	defer server.Stop()
	// An older gRPC server without Connect is supported by the Milvus SDK.
	c, err := Dial(client.Config{Address: l.Addr().String()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// Unimplemented is a response from the server, not a canceled connection.
	if _, err = c.GetVersion(ctx); status.Code(err) != codes.Unimplemented {
		t.Fatalf("expected remote Unimplemented, got %v", err)
	}
}
