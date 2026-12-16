#!/bin/sh
cd /work || exit 9
printf '$ go version\n'
go version
printf '\n$ go vet ./...\n'
go vet ./...
printf 'vet_exit=%s\n' "$?"
printf '\n$ CGO_ENABLED=0 go build -o selector-docker .\n'
CGO_ENABLED=0 go build -o selector-docker .
printf 'build_exit=%s\n' "$?"
printf '\n$ ./selector-docker -weights weights.json -candidates candidates.json\n'
./selector-docker -weights weights.json -candidates candidates.json
printf 'exit=%s\n' "$?"
printf '\n$ ./selector-docker -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 5\n'
./selector-docker -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 5
printf 'exit=%s\n' "$?"
printf '\n$ ./selector-docker -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 10\n'
./selector-docker -weights weights.json -candidates candidates.json -from 成熟度 -to 功能匹配 -step 10
printf 'exit=%s\n' "$?"
printf '\n$ ./selector-docker -weights weights-bad.json -candidates candidates.json\n'
./selector-docker -weights weights-bad.json -candidates candidates.json
printf 'exit=%s\n' "$?"
printf '\n$ ./selector-docker -weights weights.json -candidates candidates-tampered.json\n'
./selector-docker -weights weights.json -candidates candidates-tampered.json
printf 'exit=%s\n' "$?"
printf '\n$ ./selector-docker -weights weights.json -candidates candidates.json -out adr-docker.md\n'
./selector-docker -weights weights.json -candidates candidates.json -out adr-docker.md
printf 'exit=%s\n' "$?"
printf '\n$ cat adr-docker.md\n'
cat adr-docker.md
