# ingestion-service

![Coverage](https://img.shields.io/badge/Coverage-63.5%25-yellow)

A Go file-ingestion service that accepts file uploads over **two independent
transports** and stores them in S3-compatible object storage (MinIO, S3, GCS,
R2). A single binary exposes both transports as [`cobra`](https://github.com/spf13/cobra)
subcommands:

| Subcommand               | Transport            | Upload entry point              |
|--------------------------|----------------------|---------------------------------|
| `ingestion rest-server`  | chi-based REST API   | `POST /upload`                  |
| `ingestion gql-server`   | gqlgen GraphQL API   | `singleUpload` mutation         |

Both transports share the same transport-agnostic upload logic and both
authenticate callers against an **external** `identity-server` over gRPC.

## How it works

### Upload flow

1. The transport layer parses the incoming request into a `business.FileUpload`
   (REST uses `multipart/form-data` or `application/octet-stream`; GraphQL uses
   the `Upload` scalar).
2. The caller is authenticated against the identity-server and the resolved
   `userID` is attached to the upload.
3. `FileUpload.Upload` validates the content type against the allowed set,
   enforces the max file size, writes a temp file with a random hex name, uploads
   it to the bucket with `fileName`/`userID` user-metadata, and removes the temp
   file. It returns the generated object name.

**Allowed content types:** `image/jpeg`, `image/png`, `application/pdf`,
`application/octet-stream`. **Max file size:** 100 MB.

![End-to-end upload flow: both transports converge on the shared FileUpload.Upload pipeline](docs/upload-flow.png)

> Diagram source: [`docs/upload-flow.excalidraw`](docs/upload-flow.excalidraw) —
> open in [excalidraw.com](https://excalidraw.com) to edit.

### Authentication

There is no local user store. Every upload must carry a bearer token:

```
Authorization: Bearer <token>
```

The service calls the external identity-server's `Me` RPC (gRPC) to resolve the
token into a user ID. REST validates per-request inside the upload handler;
GraphQL enforces auth globally via middleware and exposes the user ID to
resolvers through the request context. Point the service at your identity-server
with the `IDENTITY_URL` environment variable.

The two transports call the same `Authenticator.CallerID`, but at different
points: REST authenticates *after* parsing (inside the handler), while GraphQL
authenticates *before* the resolver runs (in middleware).

![Authentication sequence: REST authenticates after parsing, GraphQL before the resolver runs](docs/auth-sequence.png)

> Diagram source: [`docs/auth-sequence.excalidraw`](docs/auth-sequence.excalidraw) —
> open in [excalidraw.com](https://excalidraw.com) to edit.

### Content search

Uploaded documents can be made semantically searchable. This is **opt-in** and
turns on only when `DATABASE_URL` is set (see
[Content search configuration](#content-search-optional)); with it unset, search
is disabled and upload/fetch behave exactly as above.

After a successful upload, the file is indexed **off the request path** (so
upload latency is unaffected):

1. The indexer re-fetches the stored object and extracts its text — PDFs are
   parsed to plain text, UTF-8 text passes through, and images/binary are
   skipped (not errors, just not searchable).
2. The text is split into chunks, each chunk is embedded with the configured
   backend ([Bedrock Titan v2](https://aws.amazon.com/bedrock/) or a local
   [Ollama](https://ollama.com) model), and the vectors are upserted into
   Postgres (`pgvector`).

Searching (`POST /search` or the `searchFiles` GraphQL query) embeds the query
with the same model and returns the nearest chunks, **scoped to the caller's own
`userID`** — you only ever match your own documents.

> Why Postgres + `pgvector`, and why both Bedrock and Ollama?
> See [ADR 0001](docs/adr/0001-content-search-vector-store-and-embedders.md).

## Configuration

All configuration is read from the environment:

| Variable              | Description                                               |
|-----------------------|-----------------------------------------------------------|
| `STORAGE_ENDPOINT`    | Object storage endpoint (e.g. `localhost:9000`)           |
| `STORAGE_ACCESS_KEY`  | Object storage access key                                 |
| `STORAGE_SECRET_KEY`  | Object storage secret key                                 |
| `STORAGE_USE_SSL`     | `true`/`false` — use TLS to reach storage                 |
| `STORAGE_BUCKET_NAME` | Bucket name (auto-created on startup)                     |
| `REST_PORT`           | REST listen port (must be 1024–65535)                     |
| `GQL_PORT`            | GraphQL listen port                                       |
| `IDENTITY_URL`        | identity-server gRPC address (e.g. `localhost:8096`)      |
| `REST_PUBLIC_URL`     | Public base URL of the REST server (e.g. `http://localhost:8091`), read by `gql-server` only. The GraphQL `FetchFile` resolver uses it to build the absolute `File.URL`; if unset, `URL` falls back to a host-relative `/files/{name}` path. |

For local development these are set in `mise.local.toml` (git-ignored).

### Content search (optional)

Content search is **opt-in**: it turns on only when `DATABASE_URL` is set. With
it unset, search is disabled and upload/fetch work unchanged. When set,
migrations run on startup.

| Variable         | Description                                                                 |
|------------------|-----------------------------------------------------------------------------|
| `DATABASE_URL`   | Postgres (with the `pgvector` extension) connection string. **Enables search.** |
| `EMBEDDER`       | Embedding backend: `bedrock` (default) or `ollama` (local, no AWS account)  |
| `AWS_REGION`     | Region for the Bedrock embedder                                             |
| `BEDROCK_MODEL`  | Bedrock model id (default `amazon.titan-embed-text-v2:0`)                   |
| `VECTOR_DIM`     | Embedding width (default `1024`); must match the `vector(N)` column in `vector/migrations/` |
| `EMBED_RPS`      | Bedrock request-per-second rate limit (default `5`)                        |
| `OLLAMA_URL`     | Ollama endpoint when `EMBEDDER=ollama` (default `http://localhost:11434`)  |
| `OLLAMA_MODEL`   | Ollama model when `EMBEDDER=ollama` (default `mxbai-embed-large`, 1024-dim) |

Bedrock credentials resolve via the standard AWS config chain — do not put AWS
keys in `mise.local.toml`. The Ollama model **must** output 1024-dim vectors to
match the `vector(1024)` column.

## Running locally

The fastest path brings up MinIO and both servers together via
[`process-compose`](https://github.com/F1bonacc1/process-compose):

```bash
mise run dev
```

To run a single transport (needs MinIO + identity-server reachable):

```bash
go run app/main.go rest-server   # REST only
go run app/main.go gql-server    # GraphQL only
# or:
make run-rest
make run-gql
```

### Local MinIO

`mise run dev` starts MinIO in Docker for you. To run it standalone:

```bash
docker run -d \
  -p 9000:9000 -p 9001:9001 \
  --name minio \
  -v ~/minio/data:/data \
  -e "MINIO_ROOT_USER=admin" \
  -e "MINIO_ROOT_PASSWORD=password123" \
  quay.io/minio/minio server /data --console-address ":9001"
```

The MinIO console is then available at <http://localhost:9001>.

## Using the API

### REST

Upload as raw binary (`application/octet-stream`):

```bash
curl -X POST http://localhost:8091/upload \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: image/png" \
  --data-binary @cat.png
```

Upload as `multipart/form-data` (filename supplied via the `X-Filename` header,
content in the `file` field):

```bash
curl -X POST http://localhost:8091/upload \
  -H "Authorization: Bearer <token>" \
  -H "X-Filename: cat.png" \
  -F "file=@cat.png;type=image/png"
```

Fetch a stored object by its generated object name. The bytes are streamed back
with their stored `Content-Type` (so an image renders in a browser). Auth is
required, as with upload:

```bash
curl http://localhost:8091/files/<object-name> \
  -H "Authorization: Bearer <token>"
```

Content search over your own documents (requires search to be configured):

```bash
curl -X POST http://localhost:8091/search \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"query": "quarterly revenue", "limit": 5}'
```

The response is `{"query": ..., "results": [{objectName, realName, text,
chunkIndex, score, url}, ...]}`, where `url` links to the matched document's
`/files/{name}` endpoint. `limit` defaults to 10. Search returns `503` when it
is not configured.

Health probes (for Kubernetes): `GET /liveness` and `GET /readiness`.

### GraphQL

Upload a file (returns the generated object name):

```graphql
mutation($file: Upload!) {
  singleUpload(file: $file)
}
```

Fetch a stored object's metadata (including an absolute `URL` to its REST
`/files/{name}` endpoint — see `REST_PUBLIC_URL`):

```graphql
query {
  FetchFile(Name: "<object-name>") {
    Size
    CreateAt
    UserID
    URL
    Content
  }
}
```

Search your own documents by meaning (requires search to be configured;
`limit` defaults to 10):

```graphql
query {
  searchFiles(query: "quarterly revenue", limit: 5) {
    objectName
    realName
    text
    chunkIndex
    score
    url
  }
}
```

Send the bearer token in the `Authorization` header, as with REST.

## Development

```bash
make build       # go build ./...
make test        # go test ./...
make lint        # golangci-lint run
make generate    # regenerate gqlgen code from app/gql/graph/schema.graphqls
make diagrams    # re-render docs/*.excalidraw to the committed PNGs

mise run test    # go test ./...
mise run lint    # golangci-lint run

go test -run TestUpload ./app/rest/   # run a single test
```

> `make diagrams` keeps the README images in sync after you edit a diagram
> source. It needs [`uv`](https://docs.astral.sh/uv/) and the Excalidraw render
> script from the `excalidraw-diagram` skill; override its location with
> `make diagrams RENDER=/path/to/render_excalidraw.py`.

> `app/gql/graph/schema.graphqls` is the source of truth for the GraphQL API.
> `app/gql/graph/generated/*` and `app/gql/graph/model/models_gen.go` are
> **generated** by `make generate` — do not hand-edit them.

## Project layout

- **`app/`** — composition root (`app/main.go`): builds the storage/identity clients and wires each server. Transports live under it.
- **`app/server/`** — REST HTTP server lifecycle (timeouts, graceful shutdown, port validation).
- **`app/gql/graph/`** — GraphQL server lifecycle + gqlgen code.
- **`app/rest/`** — chi router, upload handler, liveness/readiness probes.
- **`business/`** — transport-agnostic core: upload logic, request parsing, auth, gRPC client, and the content-search pipeline (extract → chunk → index → search) with the `Embedder`/`VectorStore` seams.
- **`storage/`** — thin MinIO/S3 config + client wrapper.
- **`embedding/`** — `business.Embedder` implementations: Bedrock Titan v2 and local Ollama, selected by `EMBEDDER`.
- **`vector/`** — Postgres + `pgvector` implementation of `business.VectorStore`, plus startup migrations.
- **`foundation/`** — shared HTTP response + error envelope types.

Requires **Go 1.26+**.

## Deployment

CI (`.github/workflows/go.yml`) builds, tests, and refreshes the coverage badge
on pushes/PRs to `main`. Pushing a `v*.*.*` tag builds and publishes both Docker
images from the single `Dockerfile`: the REST image uses the default, and the
GraphQL image is built with `--build-arg SERVER_CMD=gql-server`. At run time the
transport can also be selected with the `SERVER_CMD` env var.