package embedding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOllamaEmbed(t *testing.T) {
	want := []float32{0.1, 0.2, 0.3}

	var gotPath string
	var gotReq ollamaEmbedRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		_ = json.NewEncoder(w).Encode(ollamaEmbedResponse{Embeddings: [][]float32{want}})
	}))
	defer srv.Close()

	o := NewOllama(srv.URL, "mxbai-embed-large")
	got, err := o.Embed(context.Background(), "hello world")

	assert.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, "/api/embed", gotPath)
	assert.Equal(t, "mxbai-embed-large", gotReq.Model)
	assert.Equal(t, "hello world", gotReq.Input)
}

func TestOllamaEmbedErrors(t *testing.T) {
	t.Run("non-200 is an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "model not found", http.StatusNotFound)
		}))
		defer srv.Close()

		_, err := NewOllama(srv.URL, "missing").Embed(context.Background(), "x")
		assert.Error(t, err)
	})

	t.Run("empty embeddings rejected", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(ollamaEmbedResponse{Embeddings: [][]float32{}})
		}))
		defer srv.Close()

		_, err := NewOllama(srv.URL, "m").Embed(context.Background(), "x")
		assert.ErrorIs(t, err, errEmptyEmbedding)
	})

	t.Run("connection failure propagates", func(t *testing.T) {
		// Nothing listening on this URL.
		_, err := NewOllama("http://127.0.0.1:1", "m").Embed(context.Background(), "x")
		assert.Error(t, err)
	})
}
