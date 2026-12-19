#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker rm -f blackbox50 >/dev/null 2>&1 || true
