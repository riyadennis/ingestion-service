package business

import (
	"context"
	"errors"
	"strings"
)

// ErrSearchNotConfigured is returned when a content search is attempted but the
// embedder/vector store were not wired (e.g. DATABASE_URL unset). It lets a
// transport answer 503-style rather than pretend search works.
var ErrSearchNotConfigured = errors.New("content search is not configured")

var errEmptyQuery = errors.New("search query is required")

// defaultSearchLimit caps results when the caller does not specify a limit.
const defaultSearchLimit = 10

// Searcher answers content queries: embed the query with the same model used at
// index time, then ask the vector store for the nearest chunks for one user.
type Searcher struct {
	embedder Embedder
	store    VectorStore
}

// NewSearcher wires the search pipeline, returning nil when search is not
// configured. Search is safe to call on a nil *Searcher (it returns
// ErrSearchNotConfigured), so callers need not branch on "search disabled".
func NewSearcher(embedder Embedder, store VectorStore) *Searcher {
	if embedder == nil || store == nil {
		return nil
	}
	return &Searcher{embedder: embedder, store: store}
}

// Search returns the chunks most similar to query, restricted to userID's own
// documents. A non-positive limit falls back to defaultSearchLimit.
func (s *Searcher) Search(ctx context.Context, userID, query string, limit int) ([]SearchHit, error) {
	if s == nil {
		return nil, ErrSearchNotConfigured
	}
	if strings.TrimSpace(query) == "" {
		return nil, errEmptyQuery
	}
	if limit <= 0 {
		limit = defaultSearchLimit
	}

	embedding, err := s.embedder.Embed(ctx, query)
	if err != nil {
		return nil, err
	}
	return s.store.Search(ctx, userID, embedding, limit)
}
