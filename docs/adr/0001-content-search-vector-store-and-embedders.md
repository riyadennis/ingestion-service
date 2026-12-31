# 1. Content search: Postgres + pgvector, with pluggable embedders

Date: 2026-12-31

## Status

Accepted. Implemented in the content-search feature (PR #49).

## Context

The service stores uploaded files in S3-compatible object storage (MinIO) and
exposes them over two transports (REST and GraphQL). Until now, the only way to
find a file was by its object name — there was no way to find a document *by
what it says*.

We wanted semantic ("content") search: "find my documents about quarterly
revenue" rather than an exact filename or substring match. Semantic search is
done by turning text into embedding vectors and ranking stored vectors by
distance to the query vector. That raises two decisions:

1. **Where do the vectors live, and how are they queried?**
2. **What produces the embeddings**, given that (a) production runs on AWS but
   (b) developers need to run the whole thing locally, and Bedrock is not always
   available on a given AWS account (it requires per-model access grants, and on
   at least one of our accounts Titan access is currently blocked).

Constraints that shaped the decision:

- The service is small and self-contained. Every cross-cutting dependency is
  already modelled as a narrow interface in `business/` with the concrete
  adapter in an outer package (`storage`, `embedding`, `vector`). A new
  capability should follow the same seam discipline, not bolt on a new style.
- Search must be **optional**. Not every deployment wants (or can run) a
  database + embedding backend; upload/fetch must keep working with zero extra
  infrastructure.
- Every search is **per-user**: a caller may only match their own documents, so
  ranking must be combined with an owner filter.

### Alternatives considered

- **A dedicated vector database (Qdrant, Pinecone, Weaviate).** A sibling repo,
  `embedserver`, already embeds files with Bedrock and stores them in Qdrant.
  We considered calling it, or standing up Qdrant here. Rejected for this
  service: `embedserver` is standalone with no auth and is not called by any
  other repo, so reusing it would mean introducing a new network hop, a new auth
  story, and a second datastore to operate — for a feature whose data (a few
  chunks per uploaded file, scoped per user) is modest. A dedicated vector DB
  earns its keep at a scale we are nowhere near.
- **A single hard-coded embedding backend.** Rejected because it would force
  every local dev to hold a working Bedrock grant, which we cannot guarantee.

## Decision

### 1. Store embeddings in Postgres with the `pgvector` extension

A single relational store holds the chunks and their vectors
(`vector/migrations/0001_init.sql`):

- The `chunks` table carries `object_name`, `user_id`, `real_name`,
  `chunk_index`, `text`, and an `embedding vector(1024)` column.
- An **HNSW index** on `embedding vector_cosine_ops` serves approximate
  nearest-neighbour ranking via the `<=>` cosine-distance operator.
- A B-tree index on `user_id` supports the owner filter, so one SQL query does
  *both* "mine only" and "nearest" — no second system to join against.
- `UNIQUE (object_name, chunk_index)` makes re-indexing an idempotent upsert.

Using Postgres means one datastore, one connection string, one backup story, and
ordinary SQL for the owner scoping — not a separate service.

### 2. Abstract embeddings behind `business.Embedder`, with two interchangeable backends

Embedding is a one-method seam (`business.Embedder.Embed`) defined in the
business layer, pointing inward. Two adapters live in `embedding/`:

- **Bedrock Titan Embeddings V2** (`bedrock.go`) — the default, for production.
- **Ollama** (`ollama.go`, default model `mxbai-embed-large`) — a local daemon,
  no AWS account needed, for development.

The backend is selected at the composition root by the `EMBEDDER` env var
(`app/main.go:newEmbedder`): `ollama` picks the local daemon, anything else
defaults to Bedrock. Both satisfy `business.Embedder` structurally, so the rest
of the wiring is identical.

### 3. Fix the embedding width at 1024 dimensions

Both default models emit 1024-dim vectors, which matches the `vector(1024)`
column. This is deliberate: it lets a developer index locally with Ollama and a
production deployment index with Bedrock against the *same* schema, with no
migration difference. `VECTOR_DIM` is configurable, but changing it requires a
new migration that changes the column width to match.

### 4. Make search opt-in and fail safe

Search turns on only when `DATABASE_URL` is set; `vector.NewFromEnv` returns
`(nil, nil)` otherwise. The `Indexer` and `Searcher` are built nil in that case
and their methods are nil-receiver safe (`IndexAsync` is a no-op; `Search`
returns `ErrSearchNotConfigured`). Transports therefore never branch on "is
search enabled" — the decision lives in one place.

## Consequences

**Positive**

- One datastore and one operational model; no new service to deploy, secure, or
  monitor for this feature.
- Owner-scoped ranking is a single SQL query (ANN + `WHERE user_id = ?`).
- Developers can run the full pipeline locally with Ollama, with no AWS
  dependency, against the same schema production uses.
- The embedder is swappable, and the "search off" path adds zero branching to
  callers.

**Negative / trade-offs**

- **pgvector has a scaling ceiling.** At much larger corpora a dedicated vector
  DB would outperform it; if we hit that, the `VectorStore` seam is where a
  Qdrant/Pinecone adapter would slot in (possibly by adopting `embedserver`).
- **Dimensional coupling.** The column width, `VECTOR_DIM`, and the chosen
  models must agree. A model with a different dimensionality (e.g.
  `nomic-embed-text` at 768) needs a schema migration, not just an env change.
- **Cross-model embeddings must not be mixed.** A query is embedded with
  whatever backend is configured *now*, and ranked against vectors embedded at
  index time. Indexing a corpus with one model and querying with another yields
  meaningless distances. Switching backends on an existing corpus means
  re-indexing (the unique constraint makes that a safe re-upsert).
- **Two backends to maintain.** Titan and Ollama have different wire shapes and
  failure modes, so both adapters carry their own request/response handling and
  tests.

## Notes

This is the repository's first ADR; subsequent decisions should be added as new
numbered files in `docs/adr/` (Nygard format: Status, Context, Decision,
Consequences). Supersede rather than edit an accepted record.
