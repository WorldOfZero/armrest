#!/bin/sh
# The one check of the repo: Go format, vet, tests, and the issues.
set -eu
cd "$(dirname "$0")/.."
export GOFLAGS=-trimpath
bad=$(gofmt -l cmd internal)
if [ -n "$bad" ]; then
	echo "gofmt needed:" "$bad"
	exit 1
fi
go vet ./...
go test ./...
sisyphus lint
