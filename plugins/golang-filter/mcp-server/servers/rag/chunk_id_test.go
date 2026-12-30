package rag

import (
	"context"
	"testing"

	"github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/rag/embedding"
	"github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/rag/schema"
	"github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/rag/textsplitter"
	"github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/rag/vectordb"
	"github.com/google/uuid"
)

type chunkEmbedding struct{ embedding.Provider }

func (chunkEmbedding) GetEmbedding(context.Context, string) ([]float32, error) {
	return []float32{1}, nil
}

type chunkStore struct {
	vectordb.VectorStoreProvider
	docs []schema.Document
}

func (s *chunkStore) AddDoc(_ context.Context, docs []schema.Document) error {
	s.docs = append(s.docs, docs...)
	return nil
}

func TestChunkIDRoundTrip(t *testing.T) {
	store := &chunkStore{}
	client := RAGClient{vectordbProvider: store, embeddingProvider: chunkEmbedding{}, textSplitter: textsplitter.NoSplitterCharacter{}}
	for i := 0; i < 2; i++ {
		docs, err := client.CreateChunkFromText("same text", "same title")
		if err != nil || len(docs) != 1 || len(store.docs) != i+1 {
			t.Fatalf("create chunk: %v, got %d documents", err, len(docs))
		}
		id, err := uuid.Parse(docs[0].ID)
		if err != nil || id.Version() != 4 || id.Variant() != uuid.RFC4122 || store.docs[i].ID != id.String() {
			t.Fatalf("unexpected stored chunk ID %q", store.docs[i].ID)
		}
	}
	if store.docs[0].ID == store.docs[1].ID {
		t.Fatal("duplicate chunk ID")
	}
}
