package graph

import (
	"context"
	"testing"

	"github.com/riyadennis/ingestion-service/business"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

// fakeEmbedder / fakeStore satisfy the exported business seams so a real
// *business.Searcher can be built without AWS or Postgres.
type fakeEmbedder struct{}

func (fakeEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	return []float32{0.1}, nil
}

type fakeStore struct {
	hits []business.SearchHit
}

func (fakeStore) Upsert(_ context.Context, _ []business.Chunk) error { return nil }

func (f fakeStore) Search(_ context.Context, _ string, _ []float32, _ int) ([]business.SearchHit, error) {
	return f.hits, nil
}

func TestSearchFilesResolver(t *testing.T) {
	store := fakeStore{hits: []business.SearchHit{
		{ObjectName: "obj.doc", RealName: "report.pdf", Text: "a passage", ChunkIndex: 1, Score: 0.75},
	}}
	resolver := &Resolver{
		Logger:      logrus.New(),
		FileBaseURL: "http://localhost:8091",
		Searcher:    business.NewSearcher(fakeEmbedder{}, store),
	}
	q := &queryResolver{resolver}

	limit := 3
	hits, err := q.SearchFiles(authedContext(t, "user-1"), "how does it work", &limit)
	assert.NoError(t, err)
	assert.Len(t, hits, 1)
	assert.Equal(t, "obj.doc", hits[0].ObjectName)
	assert.Equal(t, "report.pdf", hits[0].RealName)
	assert.InDelta(t, 0.75, hits[0].Score, 0.001)
	// URL is built from FileBaseURL + the REST /files/{name} path.
	assert.NotNil(t, hits[0].URL)
	assert.Equal(t, "http://localhost:8091/files/obj.doc", *hits[0].URL)
}

func TestSearchFilesResolverDisabled(t *testing.T) {
	// A nil Searcher is the "search disabled" state; the resolver surfaces the
	// business error rather than panicking.
	resolver := &Resolver{Logger: logrus.New()}
	q := &queryResolver{resolver}

	_, err := q.SearchFiles(authedContext(t, "user-1"), "q", nil)
	assert.ErrorIs(t, err, business.ErrSearchNotConfigured)
}
