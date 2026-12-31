package rest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/riyadennis/ingestion-service/business"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

// fakeEmbedder / fakeStore satisfy the exported business seams so a real
// *business.Searcher can be built in the REST test without AWS or Postgres.
type fakeEmbedder struct{}

func (fakeEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	return []float32{0.1, 0.2}, nil
}

type fakeStore struct {
	hits []business.SearchHit
}

func (fakeStore) Upsert(_ context.Context, _ []business.Chunk) error { return nil }

func (f fakeStore) Search(_ context.Context, _ string, _ []float32, _ int) ([]business.SearchHit, error) {
	return f.hits, nil
}

func authedSearchRequest(body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, SearchEndpoint, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer token")
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestSearchHandler(t *testing.T) {
	logger := logrus.New()
	auth := business.NewAuthenticator(&mockIdentityClient{userID: "user-1"})

	t.Run("returns results scoped to the caller", func(t *testing.T) {
		store := fakeStore{hits: []business.SearchHit{
			{ObjectName: "abc.doc", RealName: "notes.txt", Text: "a match", ChunkIndex: 2, Score: 0.87},
		}}
		h := NewSearchHandler(logger, auth, business.NewSearcher(fakeEmbedder{}, store))

		w := httptest.NewRecorder()
		h.Search(w, authedSearchRequest(`{"query":"anything","limit":5}`))

		assert.Equal(t, http.StatusOK, w.Code)
		var resp searchResponse
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "anything", resp.Query)
		assert.Len(t, resp.Results, 1)
		assert.Equal(t, "abc.doc", resp.Results[0].ObjectName)
		assert.Equal(t, "/files/abc.doc", resp.Results[0].URL)
		assert.InDelta(t, 0.87, resp.Results[0].Score, 0.001)
	})

	t.Run("503 when search is not configured", func(t *testing.T) {
		// A nil searcher is the "disabled" state.
		h := NewSearchHandler(logger, auth, nil)

		w := httptest.NewRecorder()
		h.Search(w, authedSearchRequest(`{"query":"q"}`))

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("401 when auth fails", func(t *testing.T) {
		h := NewSearchHandler(logger, auth, business.NewSearcher(fakeEmbedder{}, fakeStore{}))

		// No Authorization header.
		req := httptest.NewRequest(http.MethodPost, SearchEndpoint, strings.NewReader(`{"query":"q"}`))
		w := httptest.NewRecorder()
		h.Search(w, req)

		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("400 on malformed body", func(t *testing.T) {
		h := NewSearchHandler(logger, auth, business.NewSearcher(fakeEmbedder{}, fakeStore{}))

		w := httptest.NewRecorder()
		h.Search(w, authedSearchRequest(`{not json`))

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}
