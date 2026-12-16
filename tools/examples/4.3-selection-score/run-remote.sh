#!/bin/sh
set -u
cd /root/luban43-20261216 || exit 9
mkdir -p raw

{
  printf '$ go version\n'
  go version
  printf '\n$ go vet ./...\n'
  go vet ./...
  printf 'vet_exit=%s\n' "$?"
  printf '\n$ CGO_ENABLED=0 go build -o selector .\n'
  CGO_ENABLED=0 go build -o selector .
  printf 'build_exit=%s\n' "$?"
  printf '\n$ ./selector -weights weights.json -candidates candidates.json\n'
  ./selector -weights weights.json -candidates candidates.json
  printf 'exit=%s\n' "$?"
  printf '\n$ ./selector -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 5\n'
  ./selector -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 5
  printf 'exit=%s\n' "$?"
  printf '\n$ ./selector -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 10\n'
  ./selector -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 10
  printf 'exit=%s\n' "$?"
  printf '\n$ ./selector -weights weights-bad.json -candidates candidates.json\n'
  ./selector -weights weights-bad.json -candidates candidates.json
  printf 'exit=%s\n' "$?"
  printf '\n$ ./selector -weights weights.json -candidates candidates-tampered.json\n'
  ./selector -weights weights.json -candidates candidates-tampered.json
  printf 'exit=%s\n' "$?"
  printf '\n$ ./selector -weights weights.json -candidates candidates.json -out adr-native.md\n'
  ./selector -weights weights.json -candidates candidates.json -out adr-native.md
  printf 'exit=%s\n' "$?"
  printf '\n$ cat adr-native.md\n'
  cat adr-native.md
} > raw/remote-native.txt 2>&1

{
  printf '$ docker --version\n'
  docker --version
  printf '\n$ docker run --rm -v /root/luban43-20261216:/work -w /work golang:1.24-alpine sh /work/inside-docker.sh\n'
  docker run --rm -v /root/luban43-20261216:/work -w /work golang:1.24-alpine sh /work/inside-docker.sh
  printf 'docker_exit=%s\n' "$?"
} > raw/remote-docker.txt 2>&1

printf 'native_lines=%s\n' "$(wc -l < raw/remote-native.txt)"
printf 'docker_lines=%s\n' "$(wc -l < raw/remote-docker.txt)"
