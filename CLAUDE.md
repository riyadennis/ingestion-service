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
                  the `Authenticator` identity module (`identity.go`), and the
                  identity gRPC client factory (`gRPC.go`).
- `storage/`    — thin MinIO config/client wrapper (works with MinIO, S3, GCS, R2).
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

## Testing conventions

- Table-driven tests with `scenarios := []struct{...}` and `t.Run(scenario.name, ...)`.
- `github.com/stretchr/testify/assert` for assertions.
- Inject `MockStorage` (implements `business.Storage`) instead of a real client.
- Fixtures live in `testdata/`.

## Conventions & gotchas

- Never hand-edit generated gqlgen files (`app/gql/graph/generated/*`,
  `app/gql/graph/model/models_gen.go`); change `schema.graphqls` and run `make generate`.
- `graph.Query.FetchFile` is declared in the schema but the resolver still
  `panic`s with "not implemented" — it is a stub.
- Add new allowed upload types to `business.AllowedTypes` **and** the
  `generateSafeFilename` extension switch together.
- Errors returned to clients go through `foundation.ErrorResponse` /
  `JSONResponse`; keep the `{status, message, error-code}` envelope consistent.
- CI (`.github/workflows/go.yml`) runs build, test, and a coverage badge on
  pushes/PRs to `main`; tagged `v*.*.*` pushes build and publish both Docker
  images from the single `Dockerfile` — REST uses the default, GraphQL is built
  with `--build-arg SERVER_CMD=gql-server` (also overridable at run time via the
  `SERVER_CMD` env var).