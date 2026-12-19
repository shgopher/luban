#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker rm -f redis41 redis41-tls >/dev/null 2>&1 || true
