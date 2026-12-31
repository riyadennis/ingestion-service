package business

import "context"

// mockEmbedder is a fake Embedder. It records the texts it was asked to embed
// and returns a fixed vector (or a configured error) so Indexer/Searcher can be
// tested without AWS.
type mockEmbedder struct {
	vec    []float32
	err    error
	inputs []string
}

func (m *mockEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	m.inputs = append(m.inputs, text)
	if m.err != nil {
		return nil, m.err
	}
	return m.vec, nil
}

// mockVectorStore is a fake VectorStore. It captures upserted chunks and returns
// configured hits/errors for searches.
type mockVectorStore struct {
	upserted  []Chunk
	upsertErr error

	hits      []SearchHit
	searchErr error
}

func (m *mockVectorStore) Upsert(_ context.Context, chunks []Chunk) error {
	if m.upsertErr != nil {
		return m.upsertErr
	}
	m.upserted = append(m.upserted, chunks...)
	return nil
}

func (m *mockVectorStore) Search(_ context.Context, _ string, _ []float32, _ int) ([]SearchHit, error) {
	if m.searchErr != nil {
		return nil, m.searchErr
	}
	return m.hits, nil
}

// fakeFetcher satisfies objectFetcher, returning a canned FileContent so the
// Indexer pipeline can run without a live MinIO (where *minio.Object cannot be
// constructed).
type fakeFetcher struct {
	fc  *FileContent
	err error
}

func (f *fakeFetcher) Fetch(_ context.Context, _ string) (*FileContent, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.fc, nil
}
