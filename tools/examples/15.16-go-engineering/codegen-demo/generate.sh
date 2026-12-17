#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

go generate .
go tool sqlc generate

mkdir -p .bin
go build -o .bin/protoc-gen-go google.golang.org/protobuf/cmd/protoc-gen-go
PATH="$PWD/.bin:$PATH" go tool buf lint
PATH="$PWD/.bin:$PATH" go tool buf generate

go tool wire ./wiretest
