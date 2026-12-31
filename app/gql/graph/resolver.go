package graph

import (
	"net/url"
	"strings"

	"github.com/sirupsen/logrus"

	"github.com/riyadennis/ingestion-service/business"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require
// here.

type Resolver struct {
	Uploader *business.BucketUpload
	Logger   *logrus.Logger
	// FileBaseURL is the public base URL of the REST server (e.g.
	// http://localhost:8091). The GraphQL server runs on a different port, so it
	// can't infer this — it is injected from config. Used to build File.URL.
	FileBaseURL string
	// Indexer embeds uploaded files for content search. It may be nil when
	// search is not configured (DATABASE_URL unset); IndexAsync is a safe no-op
	// on a nil *Indexer, so the upload resolver calls it unconditionally.
	Indexer *business.Indexer
	// Searcher answers content queries. It may be nil when search is not
	// configured; Search returns ErrSearchNotConfigured on a nil *Searcher.
	Searcher *business.Searcher
}

func NewResolver(logger *logrus.Logger, bu *business.BucketUpload, fileBaseURL string,
	indexer *business.Indexer, searcher *business.Searcher) *Resolver {
	return &Resolver{
		Uploader:    bu,
		Logger:      logger,
		FileBaseURL: fileBaseURL,
		Indexer:     indexer,
		Searcher:    searcher,
	}
}

// FileURL builds the absolute REST link that streams the given object's bytes.
// When FileBaseURL is unset it falls back to a host-relative path, which still
// works if the REST and GraphQL servers sit behind one gateway.
func (r *Resolver) FileURL(name string) string {
	return strings.TrimRight(r.FileBaseURL, "/") + "/files/" + url.PathEscape(name)
}
