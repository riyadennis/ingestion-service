.PHONY: generate build test lint run-rest run-gql diagrams

# generate regenerates the gqlgen GraphQL server code from graph/schema.graphqls.
# graph/generated/* and graph/model/models_gen.go are produced here — do not hand-edit them.
generate:
	go run github.com/99designs/gqlgen generate

build:
	go build ./...

test:
	go test ./...

lint:
	golangci-lint run

run-rest:
	go run cmd/main.go rest-server

run-gql:
	go run cmd/main.go gql-server

# diagrams re-renders the docs/*.excalidraw sources to their committed PNGs so
# the README images stay in sync after editing a diagram. Requires `uv` and the
# Excalidraw render script shipped with the excalidraw-diagram skill. Point
# RENDER at your own copy to override: make diagrams RENDER=/path/to/render.py
RENDER ?= $(HOME)/.claude/skills/excalidraw-diagram/references/render_excalidraw.py
diagrams:
	uv run --project $(dir $(RENDER)) python $(RENDER) docs/upload-flow.excalidraw
	uv run --project $(dir $(RENDER)) python $(RENDER) docs/auth-sequence.excalidraw
