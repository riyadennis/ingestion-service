package business

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSearcherDisabled(t *testing.T) {
	// A missing dependency yields a nil *Searcher, and Search on it must return
	// ErrSearchNotConfigured rather than panic.
	assert.Nil(t, NewSearcher(&mockEmbedder{}, nil))
	assert.Nil(t, NewSearcher(nil, &mockVectorStore{}))

	var disabled *Searcher
	_, err := disabled.Search(context.Background(), "user", "query", 5)
	assert.ErrorIs(t, err, ErrSearchNotConfigured)
}

func TestSearcherSearch(t *testing.T) {
	hits := []SearchHit{{ObjectName: "a", RealName: "a.txt", Text: "match", Score: 0.9}}

	scenarios := []struct {
		name      string
		query     string
		limit     int
		embedErr  error
		searchErr error
		wantErr   error
		wantHits  int
	}{
		{
			name:     "returns store hits",
			query:    "how does it work",
			limit:    3,
			wantHits: 1,
		},
		{
			name:    "empty query rejected",
			query:   "   ",
			wantErr: errEmptyQuery,
		},
		{
			name:     "embed failure propagates",
			query:    "q",
			embedErr: errors.New("embed boom"),
			wantErr:  nil, // asserted as generic error below
		},
		{
			name:      "store failure propagates",
			query:     "q",
			searchErr: errors.New("search boom"),
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			embedder := &mockEmbedder{vec: []float32{1, 2}, err: scenario.embedErr}
			store := &mockVectorStore{hits: hits, searchErr: scenario.searchErr}
			searcher := NewSearcher(embedder, store)

			got, err := searcher.Search(context.Background(), "user-1", scenario.query, scenario.limit)

			switch {
			case scenario.wantErr != nil:
				assert.ErrorIs(t, err, scenario.wantErr)
			case scenario.embedErr != nil || scenario.searchErr != nil:
				assert.Error(t, err)
			default:
				assert.NoError(t, err)
				assert.Len(t, got, scenario.wantHits)
			}
		})
	}
}

// TestSearcherDefaultsLimit confirms a non-positive limit is replaced with the
// default rather than passed through to the store as 0.
func TestSearcherDefaultsLimit(t *testing.T) {
	store := &captureLimitStore{}
	searcher := NewSearcher(&mockEmbedder{vec: []float32{1}}, store)

	_, err := searcher.Search(context.Background(), "user-1", "q", 0)
	assert.NoError(t, err)
	assert.Equal(t, defaultSearchLimit, store.gotLimit)
}

// captureLimitStore records the limit Search was invoked with.
type captureLimitStore struct {
	gotLimit int
}

func (c *captureLimitStore) Upsert(_ context.Context, _ []Chunk) error { return nil }

func (c *captureLimitStore) Search(_ context.Context, _ string, _ []float32, limit int) ([]SearchHit, error) {
	c.gotLimit = limit
	return nil, nil
}
