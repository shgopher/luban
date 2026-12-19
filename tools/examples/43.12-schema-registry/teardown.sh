#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker rm -f kafka-sr schema-registry43 >/dev/null 2>&1 || true
docker network rm sr43 >/dev/null 2>&1 || true
