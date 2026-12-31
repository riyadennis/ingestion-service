// Package vector provides the Postgres + pgvector implementation of
// business.VectorStore. Like the storage and embedding packages, it depends on
// the business layer only to produce/consume its value types (Chunk, SearchHit);
// the business layer never imports this package.
package vector

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	pgxvector "github.com/pgvector/pgvector-go/pgx"

	"github.com/riyadennis/ingestion-service/business"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store persists chunk embeddings in Postgres and answers nearest-neighbour
// queries over them.
type Store struct {
	pool *pgxpool.Pool
}

// NewFromEnv builds a Store from DATABASE_URL. It returns (nil, nil) when the
// variable is unset, which the composition root reads as "content search is
// disabled" — upload and fetch keep working without a database.
func NewFromEnv(ctx context.Context) (*Store, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, nil
	}
	return New(ctx, dsn)
}

// New connects to Postgres, applies migrations, and returns a ready Store.
// Migrations run on a one-off connection BEFORE the pool is opened, because the
// pool registers the pgvector type on each connection and that registration
// requires the extension (created by the migration) to already exist.
func New(ctx context.Context, dsn string) (*Store, error) {
	if err := migrate(ctx, dsn); err != nil {
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvector.RegisterTypes(ctx, conn)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Close releases the connection pool. Call it on shutdown.
func (s *Store) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

// Upsert replaces all chunks for the affected object(s) and inserts the new set,
// inside a single transaction so a re-index is idempotent (no duplicate rows)
// and never leaves a half-written document.
func (s *Store) Upsert(ctx context.Context, chunks []business.Chunk) error {
	if len(chunks) == 0 {
		return nil
	}

	// Distinct object names in this batch, so a re-index clears prior rows first.
	seen := make(map[string]struct{})
	var names []string
	for _, c := range chunks {
		if _, ok := seen[c.ObjectName]; !ok {
			seen[c.ObjectName] = struct{}{}
			names = append(names, c.ObjectName)
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after a successful Commit

	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE object_name = ANY($1)`, names); err != nil {
		return err
	}

	batch := &pgx.Batch{}
	for _, c := range chunks {
		batch.Queue(
			`INSERT INTO chunks (object_name, user_id, real_name, chunk_index, text, embedding)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			c.ObjectName, c.UserID, c.RealName, c.ChunkIndex, c.Text, pgvector.NewVector(c.Embedding),
		)
	}
	br := tx.SendBatch(ctx, batch)
	for range chunks {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// Search returns up to limit of userID's chunks ordered by cosine closeness to
// the query embedding. Score is cosine similarity (1 - distance): higher is closer.
func (s *Store) Search(ctx context.Context, userID string, embedding []float32, limit int) ([]business.SearchHit, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT object_name, real_name, text, chunk_index, 1 - (embedding <=> $1) AS score
		 FROM chunks
		 WHERE user_id = $2
		 ORDER BY embedding <=> $1
		 LIMIT $3`,
		pgvector.NewVector(embedding), userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hits []business.SearchHit
	for rows.Next() {
		var h business.SearchHit
		if err := rows.Scan(&h.ObjectName, &h.RealName, &h.Text, &h.ChunkIndex, &h.Score); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// migrationLockKey is an arbitrary, fixed application-defined key for the
// advisory lock below. Any constant works as long as every instance uses the
// same one.
const migrationLockKey int64 = 0x1465_7074_696f_6e // "ingestion"-ish marker

// migrate applies every embedded migration file in lexical order on a one-off
// connection. Each file is idempotent (IF NOT EXISTS), so re-running on startup
// is a cheap no-op; schema changes are added as new, higher-numbered files.
func migrate(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()

	// Serialise migrations across concurrently-starting instances. The REST and
	// GraphQL servers boot together against the same database, and
	// `CREATE EXTENSION IF NOT EXISTS` is NOT atomic — two racing calls can both
	// pass the existence check and then collide on pg_extension's unique index.
	// A session advisory lock makes the second instance wait for the first.
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, migrationLockKey) }()

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		sqlBytes, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return nil
}
