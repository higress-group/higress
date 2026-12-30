package milvusclient

import (
	"context"
	"time"

	"github.com/milvus-io/milvus-sdk-go/v2/client"
)

// Dial bounds the blocking gRPC handshake, not later operations on the client.
func Dial(config client.Config) (client.Client, error) {
	return dial(config, 10*time.Second)
}

func dial(config client.Config, timeout time.Duration) (client.Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return client.NewClient(ctx, config)
}
