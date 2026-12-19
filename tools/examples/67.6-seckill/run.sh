#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"

echo "=== principle: golang:1.27.1-bookworm --network none ==="
docker run --rm --network none \
  -v "$here/principle:/app:ro" -w /app -e GO111MODULE=off \
  golang:1.27.1-bookworm sh -c 'go run main.go'

echo "=== production: redis:8.10.2 + mysql:8.4.3 ==="
bash "$here/production/deploy_check.sh"