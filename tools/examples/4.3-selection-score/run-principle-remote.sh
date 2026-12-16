#!/bin/sh
cd /root/luban43-20261216 || exit 9
mkdir -p raw
{
  printf '$ go version\n'
  go version
  printf '\n$ go run principle/main.go\n'
  go run principle/main.go
  printf 'exit=%s\n' "$?"
} > raw/remote-principle-native.txt 2>&1
{
  printf '$ docker run --rm -v /root/luban43-20261216:/work -w /work golang:1.24-alpine go run principle/main.go\n'
  docker run --rm -v /root/luban43-20261216:/work -w /work golang:1.24-alpine go run principle/main.go
  printf 'exit=%s\n' "$?"
} > raw/remote-principle-docker.txt 2>&1
