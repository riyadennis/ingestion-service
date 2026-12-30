package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/riyadennis/ingestion-service/app/gql/graph"
	"github.com/riyadennis/ingestion-service/app/server"
	"github.com/riyadennis/ingestion-service/business"
	"github.com/riyadennis/ingestion-service/embedding"
	"github.com/riyadennis/ingestion-service/storage"
	"github.com/riyadennis/ingestion-service/vector"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

func main() {
	logger := logrus.New()
	logger.SetLevel(logrus.DebugLevel)
	cf := storage.NewEnvConfig(logger)
	ctx := context.Background()

	client, err := storage.NewClient(cf)
	if err != nil {
		logger.Fatalf("failed to initialise storage client: %v", err)
	}

	err = cf.MakeBucket(ctx, client)
	if err != nil {
		logger.Fatalf("failed to make bucket: %v", err)
	}
	bu := business.NewBucketUpload(client, cf.BucketName)
	identityClient, err := business.IdentityClient(os.Getenv("IDENTITY_URL"))
	if err != nil {
		logger.Fatalf("failed to create identity gRPC client: %v", err)
	}
	auth := business.NewAuthenticator(identityClient)

	// Content search is opt-in: a vector store is built only when DATABASE_URL is
	// set. When it is absent, store/embedder stay nil and NewIndexer/NewSearcher
	// return nil, which the transports treat as "search disabled" — upload and
	// fetch keep working with no database.
	var (
		indexer  *business.Indexer
		searcher *business.Searcher
	)
	store, err := vector.NewFromEnv(ctx)
	if err != nil {
		logger.Fatalf("failed to initialise vector store: %v", err)
	}
	if store != nil {
		defer store.Close()
		embedder, err := newEmbedder(ctx, logger)
		if err != nil {
			logger.Fatalf("failed to initialise embedder: %v", err)
		}
		indexer = business.NewIndexer(bu, embedder, store, logger)
		searcher = business.NewSearcher(embedder, store)
		logger.Info("content search enabled (vector store + embedder configured)")
	} else {
		logger.Info("content search disabled (DATABASE_URL unset)")
	}

	rootCommand := cobra.Command{Use: "ingestion"}
	restCmd := &cobra.Command{
		Use:   "rest-server",
		Short: "Start REST server",
		Run: func(cmd *cobra.Command, args []string) {
			restServer, err := server.NewServer(os.Getenv("REST_PORT"))
			if err != nil {
				logger.Fatalf("failed to initialise server: %v", err)
			}
			logger.Info("Server created")

			signal.Notify(restServer.ShutDown, os.Interrupt, syscall.SIGTERM)

			err = restServer.Run(logger, bu, auth, indexer, searcher)
			if err != nil {
				logger.Fatalf("failed to rest start server: %v", err)
			}
		},
	}
	gqlCmd := &cobra.Command{
		Use:   "gql-server",
		Short: "Start graphQL server",
		Run: func(cmd *cobra.Command, args []string) {
			gqlServer := graph.NewServer(
				logger,
				business.NewBucketUpload(client, cf.BucketName),
				auth,
				indexer,
				searcher,
				os.Getenv("GQL_PORT"),
				os.Getenv("REST_PUBLIC_URL"),
			)
			signal.Notify(gqlServer.ShutDown, os.Interrupt, syscall.SIGTERM)
			err = gqlServer.Start(os.Getenv("GQL_PORT"))
			if err != nil {
				logger.Fatalf("failed to start graphQL server: %v", err)
			}
			<-gqlServer.ShutDown
		},
	}

	rootCommand.AddCommand(restCmd, gqlCmd)
	err = rootCommand.Execute()
	if err != nil {
		logger.Fatalf("failed to run servers: %v", err)
	}
}

// newEmbedder selects the embedding backend from the EMBEDDER env var:
// "ollama" uses a local Ollama daemon (no AWS account needed); anything else
// (the default) uses AWS Bedrock Titan v2. Both satisfy business.Embedder, so
// the rest of the wiring is identical.
func newEmbedder(ctx context.Context, logger *logrus.Logger) (business.Embedder, error) {
	switch strings.ToLower(os.Getenv("EMBEDDER")) {
	case "ollama":
		logger.Info("embedder: ollama (local)")
		return embedding.NewOllamaFromEnv(), nil
	default:
		logger.Info("embedder: bedrock")
		return embedding.NewFromEnv(ctx)
	}
}
