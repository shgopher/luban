#!/usr/bin/env bash
# 63.2 原理版 + 生产版（Qdrant v1.12.5）一条龙复跑脚本。
# 依赖：Docker、curl、python3（仅用于格式化 JSON 输出）。
# 说明：二进制只编译一次放到 .bin/（不入库）；raw 输出写入 raw/。
set -euo pipefail

ROOT=$(cd "$(dirname "$0")" && pwd)
PORT=${PORT:-6333}
B="http://127.0.0.1:${PORT}"
NAME=luban632-qdrant
STORAGE=${STORAGE:-/tmp/luban632-qdrant-storage}
GO_IMAGE=golang:1.27.1-bookworm
QDRANT_IMAGE=qdrant/qdrant:v1.12.5
BIN="$ROOT/.bin"
RAW="$ROOT/raw"
mkdir -p "$BIN" "$RAW"

# 1) 先编译两个 Go 程序（生产版只依赖标准库）
docker run --rm --network none -v "$ROOT":/app -v "$BIN":/out -w /app/principle "$GO_IMAGE" \
  bash -c 'gofmt -l . && go vet ./... && go build -o /out/principle .'
docker run --rm --network none -v "$ROOT":/app -v "$BIN":/out -w /app/prod "$GO_IMAGE" \
  bash -c 'gofmt -l . && go vet ./... && go build -o /out/prod .'

# 2) 起 Qdrant v1.12.5
docker rm -f "$NAME" >/dev/null 2>&1 || true
rm -rf "$STORAGE" && mkdir -p "$STORAGE"
docker run -d --name "$NAME" -p "127.0.0.1:${PORT}:6333" \
  -v "$STORAGE":/qdrant/storage "$QDRANT_IMAGE" >/dev/null

for _ in $(seq 1 30); do
  if curl -sf "$B/" >/dev/null; then break; fi
  sleep 1
done
curl -s "$B/"; echo

# 3) 建集合：items_v1（11 点）、items_v2（11 点 + 新品 i12）、items_noindex（故意不建 hot_score 索引）
setup_collection() {
  local name=$1 data=$2
  curl -s -X PUT "$B/collections/$name" -H 'Content-Type: application/json' \
    -d '{"vectors":{"collab":{"size":2,"distance":"Dot"},"semantic":{"size":2,"distance":"Dot"}}}' >/dev/null
  curl -s -X PUT "$B/collections/$name/index?wait=true" -H 'Content-Type: application/json' \
    -d '{"field_name":"hot_score","field_schema":"integer"}' >/dev/null
  curl -s -X PUT "$B/collections/$name/points?wait=true" -H 'Content-Type: application/json' \
    -d @"$data"; echo
}
setup_collection items_v1 "$ROOT/data/points_v1.json"
setup_collection items_v2 "$ROOT/data/points_v2.json"
curl -s -X PUT "$B/collections/items_noindex" -H 'Content-Type: application/json' \
  -d '{"vectors":{"collab":{"size":2,"distance":"Dot"},"semantic":{"size":2,"distance":"Dot"}}}' >/dev/null

# 别名先指向 v1
curl -s -X POST "$B/collections/aliases" -H 'Content-Type: application/json' \
  -d '{"actions":[{"create_alias":{"collection_name":"items_v1","alias_name":"items_current"}}]}'; echo

# 4) 原理版（不联网）
docker run --rm --network none -v "$BIN":/bin2 "$GO_IMAGE" \
  bash -c 'go version && /bin2/principle' | tee "$RAW/principle-raw.txt"

# 5) 生产版正常路径
docker run --rm --network host -v "$BIN":/bin2 \
  -e QDRANT_URL="$B" -e COLLECTION=items_current "$GO_IMAGE" /bin2/prod | tee "$RAW/prod-raw.txt"

# 6) 生产版失败路径：别名背后集合不存在
set +e
docker run --rm --network host -v "$BIN":/bin2 \
  -e QDRANT_URL="$B" -e COLLECTION=items_missing "$GO_IMAGE" /bin2/prod > "$RAW/fail-missing.txt" 2>&1
rc=$?
set -e
echo "exit=$rc" >> "$RAW/fail-missing.txt"

# 7) Qdrant 内置 fusion=rrf 对拍（两路向量）
{
  echo "=== Qdrant 内置 fusion=rrf（两路向量） ==="
  curl -s -X POST "$B/collections/items_v1/points/query" -H 'Content-Type: application/json' \
    -d '{"prefetch":[{"query":[1,0],"using":"collab","limit":5},{"query":[1,0],"using":"semantic","limit":5}],"query":{"fusion":"rrf"},"limit":10,"with_payload":true}' \
    | python3 -c 'import sys,json; d=json.load(sys.stdin); print([(p["payload"]["item_id"], round(p["score"],4)) for p in d["result"]["points"]])'
  echo "=== 加 k=60 字段（v1.12.5 静默忽略） ==="
  curl -s -X POST "$B/collections/items_v1/points/query" -H 'Content-Type: application/json' \
    -d '{"prefetch":[{"query":[1,0],"using":"collab","limit":5},{"query":[1,0],"using":"semantic","limit":5}],"query":{"fusion":"rrf","k":60},"limit":10,"with_payload":true}' \
    | python3 -c 'import sys,json; d=json.load(sys.stdin); print([(p["payload"]["item_id"], round(p["score"],4)) for p in d["result"]["points"]])'
} | tee "$RAW/builtin-rrf.txt"

# 8) Qdrant HTTP 失败路径（400 / 404 原文）
{
  echo "=== 失败路径 1：hot_score 未建 range 索引，scroll order_by 报错 ==="
  curl -s -w '\nHTTP %{http_code}\n' -X POST "$B/collections/items_noindex/points/scroll" \
    -H 'Content-Type: application/json' \
    -d '{"limit":5,"order_by":{"key":"hot_score","direction":"desc"},"with_payload":true}'
  echo "=== 失败路径 2：upsert 向量维度写错（集合定义 2 维，传了 3 维） ==="
  curl -s -w '\nHTTP %{http_code}\n' -X PUT "$B/collections/items_v1/points?wait=true" \
    -H 'Content-Type: application/json' \
    -d '{"points":[{"id":99,"vector":{"semantic":[1,0,0]},"payload":{"item_id":"i99","category":"手机","hot_score":1}}]}'
  echo "=== 失败路径 3：查询不存在的集合 ==="
  curl -s -w '\nHTTP %{http_code}\n' -X POST "$B/collections/items_missing/points/query" \
    -H 'Content-Type: application/json' \
    -d '{"query":[1,0],"using":"semantic","limit":3}'
  echo "=== 失败路径 4：向量名写错 ==="
  curl -s -w '\nHTTP %{http_code}\n' -X POST "$B/collections/items_v1/points/search" \
    -H 'Content-Type: application/json' \
    -d '{"vector":{"name":"semantic_v2","vector":[1,0]},"limit":3}'
} | tee "$RAW/fail-raw.txt"

# 9) 可退：别名切到 v2 → 回滚 v1
run_brief() {
  docker run --rm --network host -v "$BIN":/bin2 \
    -e QDRANT_URL="$B" -e COLLECTION=items_current "$GO_IMAGE" /bin2/prod -brief
}
switch_alias() {
  curl -s -X POST "$B/collections/aliases" -H 'Content-Type: application/json' \
    -d "{\"actions\":[{\"delete_alias\":{\"alias_name\":\"items_current\"}},{\"create_alias\":{\"collection_name\":\"$1\",\"alias_name\":\"items_current\"}}]}"
}
{
  echo "=== 切换前：items_current -> items_v1 ==="
  run_brief
  echo "=== 切到 v2 ==="
  switch_alias items_v2; echo
  run_brief
  echo "=== 回滚到 v1 ==="
  switch_alias items_v1; echo
  run_brief
} | tee "$RAW/alias-rollback.txt"

echo "完成。清理运行：bash $ROOT/teardown.sh"
