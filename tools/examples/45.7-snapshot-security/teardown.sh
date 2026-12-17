#!/usr/bin/env bash
set -uo pipefail
export PATH=/opt/homebrew/bin:$PATH
docker rm -f es457 >/dev/null 2>&1 || true
docker volume rm es457-data >/dev/null 2>&1 || true
rm -rf /tmp/es457-backup
echo 'es457 与备份目录已清理'
