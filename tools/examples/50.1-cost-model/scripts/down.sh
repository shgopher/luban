#!/usr/bin/env bash
# 50.1 收回：停两个指标服务、删三个容器和两个数据卷
set -euo pipefail
dir="$(cd "$(dirname "$0")/.." && pwd)"
cd "$dir"
for f in .cache/svc-low.pid .cache/svc-high.pid .cache/svc-200k.pid; do
  if [ -f "$f" ]; then kill "$(cat "$f")" 2>/dev/null || true; rm -f "$f"; fi
done
docker rm -f prom501 vm501 prom521 >/dev/null 2>&1 || true
docker volume rm prom501-data vm501-data >/dev/null 2>&1 || true
echo "cleaned: containers and volumes removed"
