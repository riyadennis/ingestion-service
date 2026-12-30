# CLAUDE.md

Guidance for working in this repository.

## What this is

A Go file-ingestion service that accepts file uploads over **two independent
transports** and stores them in S3-compatible object storage (MinIO). A single
binary (`app/main.go`) exposes both transports as `cobra` subcommands:

- `ingestion rest-server` — chi-based REST API, uploads via `POST /upload`
- `ingestion gql-server`   — gqlgen GraphQL API, uploads via the `singleUpload` mutation

Both share the same `business` upload logic and both authenticate callers
against an **external** `identity-server` over gRPC (see Authentication below).

## Commands

```bash
mise run dev     # bring up MinIO + both servers via process-compose
mise run test    # go test ./...
mise run lint    # golangci-lint run

make generate    # regenerate gqlgen code from app/gql/graph/schema.graphqls
make build       # go build ./...
make test        # go test ./...
make lint        # golangci-lint run
make run-rest    # go run app/main.go rest-server
make run-gql     # go run app/main.go gql-server

go run app/main.go rest-server   # REST only (needs MinIO + identity running)
go run app/main.go gql-server    # GraphQL only
go test ./...                    # run all tests
go test -run TestUpload ./app/rest/  # single test
```

Local MinIO for development (or use `mise run dev`, which starts it in Docker):

```bash
docker run -d -p 9000:9000 -p 9001:9001 --name minio \
  -v ~/minio/data:/data \
  -e "MINIO_ROOT_USER=admin" -e "MINIO_ROOT_PASSWORD=password123" \
  quay.io/minio/minio server /data --console-address ":9001"
```

## Architecture & layering

Packages are layered; dependencies point downward. Respect this when adding code:

- `app/`            — composition root (`app/main.go`): builds the storage client,
                  identity gRPC client, and `BucketUpload`, then wires them into
                  whichever server the subcommand selects. All DI happens here.
                  The transports live under it (`app/rest`, `app/server`,
                  `app/gql/graph`), mirroring identity-server's layout.
- `app/server/`     — REST HTTP server lifecycle (timeouts, graceful shutdown, port validation).
- `app/gql/graph/`  — GraphQL server lifecycle + gqlgen code. `schema.graphqls` is
                  the source of truth; `app/gql/graph/generated/` and
                  `app/gql/graph/model/models_gen.go` are **generated** (`make generate`) — do not hand-edit.
- `app/rest/`       — chi router, upload handler, k8s liveness/readiness probes.
- `business/`   — transport-agnostic core: `FileUpload.Upload`, request parsing
                  (`HandleFormData`/`HandleBinaryData`), filename sanitization,
                  the `Authenticator` identity module (`identity.go`), the
                  identity gRPC client factory (`gRPC.go`), and the content-search
                  pipeline (`extract.go`, `chunk.go`, `index.go`, `search.go`,
                  with the `Embedder`/`VectorStore` seams in `vector.go`).
- `storage/`    — thin MinIO config/client wrapper (works with MinIO, S3, GCS, R2).
- `embedding/`  — `business.Embedder` implementations: Bedrock Titan v2
                  (`bedrock.go`) and local Ollama (`ollama.go`), selected by `EMBEDDER`.
- `vector/`     — Postgres + pgvector implementation of `business.VectorStore`,
                  plus startup migrations (`vector/migrations/`).
- `foundation/` — shared HTTP response + error envelope types.

Key seam: `business.Storage` is a one-method interface (`FPutObject`) that the
real `*minio.Client` satisfies. Tests inject a `MockStorage` — depend on this
interface, not on `*minio.Client`, in business/handler code.

## Upload flow

1. Transport layer parses the request into a `business.FileUpload`
   (REST: `HandleFormData` for `multipart/form-data`, else `HandleBinaryData`
   for `application/octet-stream`; GraphQL: the `graphql.Upload` scalar).
2. Caller is authenticated and the `userID` is attached (see below).
3. `FileUpload.Upload` validates the content type against `AllowedTypes`
   (jpeg/png/pdf/octet-stream), enforces `MaxFileSize` (100 MB), writes a temp
   file named with a random hex string via `generateSafeFilename`, then
   `FPutObject`s it to the bucket with `fileName`/`userID` user-metadata, and
   removes the temp file.

## Authentication

There is no local user store. Auth is a single deep module,
`business.Authenticator`, built once in `app/` from the identity gRPC client
(`business.NewAuthenticator`) and threaded into both transports. Configure the
identity-server target with the `IDENTITY_URL` env var.

- `Authenticator.CallerID(ctx, r)` reads the `Bearer <token>` `Authorization`
  header and calls the external identity-server's `Me` RPC (gRPC, insecure
  transport) to resolve a `business.UserID`. It rejects a missing/malformed
  header and a nil/empty identity, so a returned `UserID` is always non-empty —
  callers do not re-check.
- REST calls `CallerID` per-request inside the upload handler.
- GraphQL enforces auth globally via `Authenticator.NeedsAuthMiddleWare`, which
  stores the `UserID` in the request context under an **unexported** key.
  Resolvers read it back through `business.CallerIDFromContext(ctx)` (returns an
  error if absent) — never a raw `context.Value` type assertion.

## Configuration (env vars)

All config is read from the environment (see `mise.local.toml` for local values):

- `STORAGE_ENDPOINT`, `STORAGE_ACCESS_KEY`, `STORAGE_SECRET_KEY`,
  `STORAGE_USE_SSL`, `STORAGE_BUCKET_NAME` — object storage (the bucket is
  auto-created on startup via `Config.MakeBucket`).
- `REST_PORT`, `GQL_PORT` — listen ports (must be 1024–65535; validated for REST).
- `IDENTITY_URL` — identity-server gRPC address.
- `REST_PUBLIC_URL` — public base URL of the REST server (e.g.
  `http://localhost:8091`), read by the GraphQL `gql-server` only. The GraphQL
  `FetchFile` resolver uses it to build `File.URL`, the absolute link to the REST
  `/files/{name}` endpoint. If unset, `File.URL` falls back to a host-relative
  `/files/{name}` path.
- `DATABASE_URL` — Postgres (with the `pgvector` extension) connection string.
  **Content search is opt-in: when `DATABASE_URL` is unset, search is disabled
  and upload/fetch work unchanged.** When set, migrations run on startup.
- `EMBEDDER` — embedding backend when search is enabled: `bedrock` (default) or
  `ollama` (local, no AWS account needed — useful for dev). Selected in
  `app/main.go` via `newEmbedder`.
- `AWS_REGION`, `BEDROCK_MODEL` (default `amazon.titan-embed-text-v2:0`),
  `VECTOR_DIM` (default `1024`), `EMBED_RPS` (default `5`) — the Bedrock embedder.
  Credentials resolve via the standard AWS config chain; do not put AWS keys in
  `mise.local.toml`. `VECTOR_DIM` must match the `vector(N)` width in
  `vector/migrations/`.
- `OLLAMA_URL` (default `http://localhost:11434`), `OLLAMA_MODEL` (default
  `mxbai-embed-large`) — the Ollama embedder (`EMBEDDER=ollama`). The model MUST
  output 1024-dim vectors to match the `vector(1024)` column (mxbai-embed-large
  does; nomic-embed-text at 768 would need a schema change). From a container,
  set `OLLAMA_URL=http://host.docker.internal:11434` (host's Ollama), not localhost.

## Content search (embeddings + pgvector)

After a successful upload, the file is indexed for semantic search **off the
request path** (`business.Indexer.IndexAsync`, called from both the REST `Upload`
handler and the GraphQL `singleUpload` resolver). The indexer re-fetches the
object via `BucketUpload.Fetch`, extracts text (`business.ExtractText` — PDF +
UTF-8 text; images/binary are skipped, not errors), chunks it
(`business.ChunkText`), embeds each chunk with the configured `Embedder`
(Bedrock or Ollama), and upserts into the
`chunks` table. Search (`searchFiles` GraphQL query / `POST /search`) embeds the
query and returns the caller's nearest chunks, **scoped to their `userID`**.

New seams mirror `business.Storage`: `business.Embedder` (impl in `embedding/`,
Bedrock Titan v2) and `business.VectorStore` (impl in `vector/`, pgx + pgvector).
Both are injected in `app/main.go`; when search is disabled they are nil and the
`Indexer`/`Searcher` degrade to no-op / `ErrSearchNotConfigured` via nil-receiver
methods, so transports never branch on "search off". DB schema changes are **new**
files in `vector/migrations/` — never edit an existing migration.

## Testing conventions

- Table-driven tests with `scenarios := []struct{...}` and `t.Run(scenario.name, ...)`.
- `github.com/stretchr/testify/assert` for assertions.
- Inject `MockStorage` (implements `business.Storage`) instead of a real client.
- Fixtures live in `testdata/`.

## Conventions & gotchas

- Never hand-edit generated gqlgen files (`app/gql/graph/generated/*`,
  `app/gql/graph/model/models_gen.go`); change `schema.graphqls` and run `make generate`.
- `graph.Query.searchFiles` is the content-search entry point; keep it and the
  REST `POST /search` handler behaviour-compatible since both call
  `business.Searcher`.
- Add new allowed upload types to `business.AllowedTypes` **and** the
  `generateSafeFilename` extension switch together.
- Errors returned to clients go through `foundation.ErrorResponse` /
  `JSONResponse`; keep the `{status, message, error-code}` envelope consistent.
- CI (`.github/workflows/go.yml`) runs build, test, and a coverage badge on
  pushes/PRs to `main`; tagged `v*.*.*` pushes build and publish both Docker
  images from the single `Dockerfile` — REST uses the default, GraphQL is built
  with `--build-arg SERVER_CMD=gql-server` (also overridable at run time via the
  `SERVER_CMD` env var).