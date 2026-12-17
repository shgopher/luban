#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
source ./env.sh

docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
echo "cleaned: $CONTAINER removed; left luban604 containers: $(docker ps -aq --filter name=luban604 | wc -l)"