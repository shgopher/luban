#!/usr/bin/env bash
set -uo pipefail
export PATH=/opt/homebrew/bin:$PATH
docker rm -f es456 >/dev/null 2>&1 || true
docker volume rm es456-data >/dev/null 2>&1 || true
echo 'es456 已清理'
