.PHONY: generate build test lint run-rest run-gql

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
