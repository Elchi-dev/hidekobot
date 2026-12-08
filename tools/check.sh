#!/bin/sh
# Everything CI checks, before a push: formatting, vet, tests (including the design rules).
set -e
cd "$(dirname "$0")/.."
bad=$(gofmt -l .)
if [ -n "$bad" ]; then echo "not formatted:"; echo "$bad"; exit 1; fi
go vet ./...
go test -race ./...
echo "check: ok"
