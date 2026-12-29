# ingestion-service

![Coverage](https://img.shields.io/badge/Coverage-75.2%25-brightgreen)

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

For local development these are set in `mise.local.toml` (git-ignored).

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

Health probes (for Kubernetes): `GET /liveness` and `GET /readiness`.

### GraphQL

```graphql
mutation($file: Upload!) {
  singleUpload(file: $file)   # returns the generated object name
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
- **`business/`** — transport-agnostic core: upload logic, request parsing, auth, gRPC client.
- **`storage/`** — thin MinIO/S3 config + client wrapper.
- **`foundation/`** — shared HTTP response + error envelope types.

Requires **Go 1.26+**.

## Deployment

CI (`.github/workflows/go.yml`) builds, tests, and refreshes the coverage badge
on pushes/PRs to `main`. Pushing a `v*.*.*` tag builds and publishes both Docker
images from the single `Dockerfile`: the REST image uses the default, and the
GraphQL image is built with `--build-arg SERVER_CMD=gql-server`. At run time the
transport can also be selected with the `SERVER_CMD` env var.