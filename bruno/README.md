# Bruno collection — ingestion-service

API requests for both transports of the ingestion service, in Bruno's
`opencollection` YAML format (same style as the `identity-server` and
`embedserver` collections).

## Open it

Open the `bruno/` folder as a collection in [Bruno](https://www.usebruno.com/)
and select the **local** environment.

## Environment (`environments/local.yml`)

| Variable | Default | Purpose |
|---|---|---|
| `base_url` | `http://localhost:8091` | REST server (`rest-server`) |
| `gql_url` | `http://localhost:8093/graphql` | GraphQL server (`gql-server`) |
| `identity_url` | `http://localhost:8095` | external identity-server (for login) |
| `email` / `password` | _(set locally)_ | login credentials — fill these in your env, don't commit them |
| `access_token` | `""` | JWT sent as Bearer on protected requests (auto-filled) |

Ports match `zarf/docker-compose.yaml`. `identity_url` assumes identity-server's
REST endpoint is reachable on `:8095` (it is published by identity-server's own
compose).

## Auth flow

This service issues no tokens — it validates them against identity-server over
gRPC. So:

1. Run **Get Token (identity)** — logs in via HTTP Basic auth. Its
   `after-response` script **automatically stores** the JWT in the
   `access_token` environment variable (no copy-paste).
2. Run any protected request — they all send `{{access_token}}` as a Bearer
   token, so they just work.

Run **Get Token** once per session, and again when the token expires (~1h).
If the user doesn't exist yet, register it first via identity-server's own
collection.

## Requests

| Request | Transport | Notes |
|---|---|---|
| Get Token (identity) | REST (identity) | Basic auth → JWT |
| Upload (multipart) | REST | `multipart/form-data`, pick a `file` field |
| Upload (binary) | REST | `application/octet-stream`, `X-Filename` header |
| Liveness | REST | k8s probe, no auth |
| Readiness | REST | k8s probe, no auth |
| Single Upload (GraphQL multipart) | HTTP (multipart) | GraphQL upload via graphql-multipart-request spec; pick a file for the `0` field |
| GraphQL Fetch File | GraphQL | `FetchFile` query — resolver is a stub (panics) |

> GraphQL file upload uses **Single Upload (GraphQL multipart)**, which is an
> HTTP request rather than a Bruno GraphQL request: the `Upload` scalar can't be
> sent as JSON, so it uses the multipart spec (`operations` + `map` + file part
> `0`). Select a jpeg/png/pdf for the `0` field before sending.
