package business

import "context"

// Embedder turns a piece of text into a vector embedding. It is a one-method
// seam, mirroring Storage: the concrete implementation (AWS Bedrock) lives in
// the embedding package and depends inward on this interface, and tests inject a
// fake. Keeping the contract here keeps the business layer free of AWS imports.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// Chunk is a single embeddable passage of a stored object together with the
// metadata needed to trace it back to its file and owner. It is what the Indexer
// produces and the VectorStore persists.
type Chunk struct {
	// ObjectName is the generated MinIO object name (the random hex filename),
	// so a hit can be fetched/streamed through the existing file endpoints.
	ObjectName string
	// UserID is the uploader; the VectorStore scopes every search to it so a
	// caller only matches their own documents.
	UserID string
	// RealName is the original filename, carried through for display.
	RealName string
	// ChunkIndex is the 0-based position of this passage within the document.
	ChunkIndex int
	// Text is the passage itself, returned verbatim in search results.
	Text string
	// Embedding is the vector for Text. Set by the Indexer before Upsert; empty
	// on the query side, where the embedding is passed to Search separately.
	Embedding []float32
}

// SearchHit is one nearest-neighbour match returned by a content search.
type SearchHit struct {
	ObjectName string
	RealName   string
	Text       string
	ChunkIndex int
	// Score is the similarity of the hit to the query (higher is closer).
	Score float32
}

// VectorStore persists chunk embeddings and answers nearest-neighbour queries
// scoped to a single user. The concrete implementation (Postgres + pgvector)
// lives in the vector package; tests inject a fake.
type VectorStore interface {
	// Upsert stores (or replaces) the embeddings for a set of chunks.
	Upsert(ctx context.Context, chunks []Chunk) error
	// Search returns up to limit chunks for userID ordered by closeness to the
	// query embedding.
	Search(ctx context.Context, userID string, embedding []float32, limit int) ([]SearchHit, error)
}
