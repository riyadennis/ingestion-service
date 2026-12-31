package business

import (
	"context"
	"errors"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

func newTestIndexer(f objectFetcher, e Embedder, s VectorStore) *Indexer {
	i := NewIndexer(f, e, s, logrus.New())
	return i
}

func TestNewIndexerDisabledWhenDepsMissing(t *testing.T) {
	// Any missing dependency disables indexing (nil *Indexer), and IndexAsync on
	// it must be a safe no-op.
	assert.Nil(t, NewIndexer(&fakeFetcher{}, &mockEmbedder{}, nil, logrus.New()))
	assert.Nil(t, NewIndexer(&fakeFetcher{}, nil, &mockVectorStore{}, logrus.New()))

	var disabled *Indexer
	assert.NotPanics(t, func() { disabled.IndexAsync("obj", "user") })
}

func TestIndexerIndex(t *testing.T) {
	embedding := []float32{0.1, 0.2, 0.3}

	scenarios := []struct {
		name        string
		fc          *FileContent
		fetchErr    error
		embedErr    error
		upsertErr   error
		wantErr     bool
		wantUpserts int
	}{
		{
			name: "text file is chunked, embedded and upserted",
			fc: &FileContent{
				RealName:    "notes.txt",
				UserID:      "user-1",
				ContentType: "text/plain",
				Content:     "the quick brown fox",
			},
			wantUpserts: 1,
		},
		{
			name: "image is skipped without error or upsert",
			fc: &FileContent{
				RealName:    "pic.jpg",
				ContentType: "image/jpeg",
				Content:     "\xff\xd8\xff",
			},
			wantUpserts: 0,
		},
		{
			name: "whitespace-only text yields no chunks and no upsert",
			fc: &FileContent{
				RealName:    "blank.txt",
				ContentType: "text/plain",
				Content:     "   \n\t  ",
			},
			wantUpserts: 0,
		},
		{
			name:     "fetch failure propagates",
			fetchErr: errors.New("boom"),
			wantErr:  true,
		},
		{
			name: "embed failure propagates",
			fc: &FileContent{
				ContentType: "text/plain",
				Content:     "some text",
			},
			embedErr: errors.New("bedrock down"),
			wantErr:  true,
		},
		{
			name: "upsert failure propagates",
			fc: &FileContent{
				ContentType: "text/plain",
				Content:     "some text",
			},
			upsertErr: errors.New("db down"),
			wantErr:   true,
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			fetcher := &fakeFetcher{fc: scenario.fc, err: scenario.fetchErr}
			embedder := &mockEmbedder{vec: embedding, err: scenario.embedErr}
			store := &mockVectorStore{upsertErr: scenario.upsertErr}
			indexer := newTestIndexer(fetcher, embedder, store)

			err := indexer.index(context.Background(), "object-name", "user-1")
			if scenario.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Len(t, store.upserted, scenario.wantUpserts)
			for _, c := range store.upserted {
				assert.Equal(t, "object-name", c.ObjectName)
				assert.Equal(t, "user-1", c.UserID)
				assert.Equal(t, embedding, c.Embedding)
				assert.NotEmpty(t, c.Text)
			}
		})
	}
}
