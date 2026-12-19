#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker rm -f vm50 prom1 prom2 promfed >/dev/null 2>&1 || true
docker network rm obs50 >/dev/null 2>&1 || true
