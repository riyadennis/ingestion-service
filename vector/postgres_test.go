package vector

import (
	"context"
	"os"
	"testing"

	"github.com/riyadennis/ingestion-service/business"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStoreRoundTrip is an integration test: it needs a real Postgres with the
// pgvector extension available. Set TEST_DATABASE_URL to run it (e.g. the local
// dev stack); otherwise it is skipped, so unit CI without a DB stays green.
func TestStoreRoundTrip(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run the pgvector integration test")
	}

	ctx := context.Background()
	store, err := New(ctx, dsn)
	require.NoError(t, err)
	defer store.Close()

	// A tiny but valid 1024-dim vector (matches the migration's vector(1024)).
	vec := make([]float32, 1024)
	vec[0] = 1

	chunks := []business.Chunk{
		{ObjectName: "obj-test", UserID: "user-a", RealName: "a.txt", ChunkIndex: 0, Text: "hello world", Embedding: vec},
	}
	require.NoError(t, store.Upsert(ctx, chunks))

	// Re-upsert must replace, not duplicate.
	require.NoError(t, store.Upsert(ctx, chunks))

	hits, err := store.Search(ctx, "user-a", vec, 5)
	require.NoError(t, err)
	assert.Len(t, hits, 1)
	assert.Equal(t, "obj-test", hits[0].ObjectName)

	// A different user must not see user-a's chunk.
	otherHits, err := store.Search(ctx, "user-b", vec, 5)
	require.NoError(t, err)
	assert.Empty(t, otherHits)
}
