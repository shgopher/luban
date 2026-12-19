#!/usr/bin/env bash
set -uo pipefail
cd /root/luban648/64.8-agent-harness
rm -f raw/.principle.done
{
  echo "\$ docker run --rm -v principle:/src -w /src golang:1.27.1-bookworm bash -c 'go version; gofmt -l .; go vet ./...; go run .'"
  docker run --rm -v /root/luban648/64.8-agent-harness/principle:/src -w /src -e GOCACHE=/tmp/gocache golang:1.27.1-bookworm bash -c 'go version; echo "gofmt -l .:"; gofmt -l .; echo "go vet ./...:"; go vet ./... && echo VET_OK; echo "go run .:"; go run .'
} > raw/00-principle.txt 2>&1
echo DONE_$? > raw/.principle.done