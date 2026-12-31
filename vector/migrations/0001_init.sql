-- Initial schema for content search. Every statement is idempotent so this
-- migration is safe to re-apply on startup. Schema changes must go in a NEW
-- numbered file; never edit this one.

-- pgvector provides the vector column type and the distance operators.
CREATE EXTENSION IF NOT EXISTS vector;

-- One row per embedded passage. vector(1024) matches Titan Embeddings V2's
-- default dimensionality; if VECTOR_DIM is changed, this width must change too
-- (in a new migration).
CREATE TABLE IF NOT EXISTS chunks (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    object_name text         NOT NULL,
    user_id     text         NOT NULL,
    real_name   text         NOT NULL,
    chunk_index int          NOT NULL,
    text        text         NOT NULL,
    embedding   vector(1024) NOT NULL,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    UNIQUE (object_name, chunk_index)
);

-- Searches always filter by the owning user before ranking.
CREATE INDEX IF NOT EXISTS chunks_user_id_idx ON chunks (user_id);

-- Approximate nearest-neighbour index for cosine distance (the <=> operator).
CREATE INDEX IF NOT EXISTS chunks_embedding_idx
    ON chunks USING hnsw (embedding vector_cosine_ops);
