#!/usr/bin/env bash
# 织网第一步：从旧系统原样录下 12 条黄金快照（不评判对错）。
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
docker run --rm --network "$NET" \
  -v "$PWD/replay:/work/replay:ro" \
  -v "$PWD/cases.tsv:/work/cases.tsv:ro" \
  -v "$PWD:/work/out" \
  "$GO_IMAGE" sh -c "cd /work/replay && GO111MODULE=off go run main.go -mode record -target http://luban589-legacy:8080 -cases /work/cases.tsv -golden /work/out/golden.jsonl"
