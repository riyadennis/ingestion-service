package business

import (
	"context"
	"errors"
	"time"

	"github.com/sirupsen/logrus"
)

// defaultIndexTimeout bounds a single background indexing run. Embedding is
// sequential and rate-limited, so a large document can take a while; this is
// generous but still prevents a stuck run from leaking a goroutine forever.
const defaultIndexTimeout = 10 * time.Minute

// objectFetcher is the slice of BucketUpload the Indexer needs: pull a stored
// object's bytes + metadata back out of storage. *BucketUpload satisfies it, and
// a fake satisfies it in tests (sidestepping the un-constructable *minio.Object).
type objectFetcher interface {
	Fetch(ctx context.Context, objectName string) (*FileContent, error)
}

// Indexer turns a freshly uploaded object into searchable vectors:
// fetch → extract text → chunk → embed each chunk → upsert. It runs off the
// request path (see IndexAsync) so upload latency is unaffected.
type Indexer struct {
	fetcher  objectFetcher
	embedder Embedder
	store    VectorStore
	logger   *logrus.Logger
	timeout  time.Duration
}

// NewIndexer wires the indexing pipeline. It returns nil when embeddings or the
// vector store are not configured (e.g. DATABASE_URL unset); IndexAsync is a
// no-op on a nil *Indexer, so callers never need to branch on "search disabled".
func NewIndexer(fetcher objectFetcher, embedder Embedder, store VectorStore, logger *logrus.Logger) *Indexer {
	if fetcher == nil || embedder == nil || store == nil {
		return nil
	}
	return &Indexer{
		fetcher:  fetcher,
		embedder: embedder,
		store:    store,
		logger:   logger,
		timeout:  defaultIndexTimeout,
	}
}

// IndexAsync indexes an object in the background and returns immediately. It
// deliberately does NOT use the caller's request context — that is cancelled the
// moment the upload handler returns — spawning instead with a fresh, timeout-
// bounded context. Failures are logged, not surfaced: the file is already stored
// and fetchable; it just won't be searchable until a successful (re)index.
func (i *Indexer) IndexAsync(objectName, userID string) {
	if i == nil {
		return // indexing disabled: no embedder / vector store configured
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), i.timeout)
		defer cancel()
		if err := i.index(ctx, objectName, userID); err != nil {
			i.logger.Errorf("failed to index object %q: %v", objectName, err)
		}
	}()
}

// index is the synchronous pipeline, kept separate from the goroutine so it is
// directly unit-testable.
func (i *Indexer) index(ctx context.Context, objectName, userID string) error {
	fc, err := i.fetcher.Fetch(ctx, objectName)
	if err != nil {
		return err
	}

	text, err := ExtractText(fc.ContentType, []byte(fc.Content))
	if err != nil {
		if errors.Is(err, ErrNoExtractableText) {
			// Not a failure — images and binary payloads are simply not indexed.
			i.logger.Infof("skipping non-text object %q (%s)", objectName, fc.ContentType)
			return nil
		}
		return err
	}

	passages := ChunkText(text)
	if len(passages) == 0 {
		return nil
	}

	chunks := make([]Chunk, 0, len(passages))
	for idx, passage := range passages {
		embedding, err := i.embedder.Embed(ctx, passage)
		if err != nil {
			return err
		}
		chunks = append(chunks, Chunk{
			ObjectName: objectName,
			UserID:     userID,
			RealName:   fc.RealName,
			ChunkIndex: idx,
			Text:       passage,
			Embedding:  embedding,
		})
	}

	return i.store.Upsert(ctx, chunks)
}
