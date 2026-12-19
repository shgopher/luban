#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker rm -f backend47 nginx47 >/dev/null 2>&1 || true
docker network rm cache47 >/dev/null 2>&1 || true
