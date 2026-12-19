#!/usr/bin/env bash
# 生产版演示：Qdrant 1.12.4（Docker，REST API）。
# 同一组输入：原理版的 6 条二维向量 + 查询 [1.5, 0]，top-2。
set -euo pipefail

Q=${QDRANT_URL:-http://127.0.0.1:16333}
H='Content-Type: application/json'

req() { # req <METHOD> <PATH> [BODY]：打印 HTTP 状态码 + 原始响应体
  local method=$1 path=$2 body=${3:-}
  local out code
  if [ -n "$body" ]; then
    out=$(curl -sS -o /tmp/luban646-body.json -w '%{http_code}' -X "$method" "$Q$path" -H "$H" -d "$body")
  else
    out=$(curl -sS -o /tmp/luban646-body.json -w '%{http_code}' -X "$method" "$Q$path")
  fi
  code=$out
  echo "HTTP $code"
  cat /tmp/luban646-body.json; echo
}

# 清掉上一轮同名集合 / 别名（只碰本演示的三个名字）
curl -sS -X POST "$Q/collections/aliases" -H "$H" \
  -d '{"actions":[{"delete_alias":{"alias_name":"docs_current"}}]}' >/dev/null 2>&1 || true
curl -sS -X DELETE "$Q/collections/docs_v1" >/dev/null 2>&1 || true
curl -sS -X DELETE "$Q/collections/docs_v2" >/dev/null 2>&1 || true

echo "=== [1] 版本与健康 ==="
curl -sS "$Q/" | jq -c '{title,version,commit}'
curl -sS "$Q/healthz"; echo

echo "=== [2] 建集合 docs_v1：2 维、Euclid 距离 ==="
req PUT /collections/docs_v1 '{"vectors":{"size":2,"distance":"Euclid"}}'

echo "=== [3] 给 tenant 建 keyword payload 索引 ==="
req PUT '/collections/docs_v1/index?wait=true' '{"field_name":"tenant","field_schema":"keyword"}'

echo "=== [4] 写入 6 条文档（与原理版同一组数据）==="
req PUT '/collections/docs_v1/points?wait=true' '{"points":[
 {"id":1,"vector":[1,0],"payload":{"tenant":"t1","text":"手机电池不耐用，想买充电宝"}},
 {"id":2,"vector":[0,2],"payload":{"tenant":"t1","text":"65W 快充充电器"}},
 {"id":3,"vector":[1,2],"payload":{"tenant":"t1","text":"双人露营帐篷"}},
 {"id":4,"vector":[4,0],"payload":{"tenant":"t2","text":"户外防晒衣"}},
 {"id":5,"vector":[3.5,0],"payload":{"tenant":"t2","text":"咖啡豆 中度烘焙"}},
 {"id":6,"vector":[5,0],"payload":{"tenant":"t2","text":"婴儿纸尿裤 大包装"}}
]}'

echo "=== [5] 不过滤检索 top-2（对应原理版暴力真值）==="
curl -sS -X POST "$Q/collections/docs_v1/points/search" -H "$H" \
  -d '{"vector":[1.5,0],"limit":2,"with_payload":true}' | jq -c '.result'

echo "=== [6] 召回前按 tenant=t1 过滤（权限隔离）==="
curl -sS -X POST "$Q/collections/docs_v1/points/search" -H "$H" \
  -d '{"vector":[1.5,0],"limit":2,"with_payload":true,"filter":{"must":[{"key":"tenant","match":{"value":"t1"}}]}}' | jq -c '.result'

echo "=== [7] 失败路径 1：向量维度写错（2 维集合灌 3 维）==="
req PUT '/collections/docs_v1/points?wait=true' '{"points":[{"id":7,"vector":[1,2,3]}]}'

echo "=== [8] 失败路径 2：集合名写错 ==="
req POST /collections/docs_missing/points/search '{"vector":[1.5,0],"limit":1}'

echo "=== [9] 可退 1：误灌坏批次 → 按过滤条件删除回滚 ==="
echo "-- 误灌 id=7/8（tenant=t1 的草稿）"
req PUT '/collections/docs_v1/points?wait=true' '{"points":[
 {"id":7,"vector":[1.4,0],"payload":{"tenant":"t1","text":"误灌草稿 A"}},
 {"id":8,"vector":[1.6,0],"payload":{"tenant":"t1","text":"误灌草稿 B"}}
]}'
echo "-- 灌入后 count=8，top-2 被草稿占满"
req POST '/collections/docs_v1/points/count' '{"exact":true}'
curl -sS -X POST "$Q/collections/docs_v1/points/search" -H "$H" \
  -d '{"vector":[1.5,0],"limit":2,"with_payload":true}' | jq -c '.result'
echo "-- 按 has_id 过滤删除坏批次"
req POST '/collections/docs_v1/points/delete?wait=true' '{"filter":{"must":[{"has_id":[7,8]}]}}'
echo "-- 回滚后 count=6，top-2 恢复"
req POST '/collections/docs_v1/points/count' '{"exact":true}'
curl -sS -X POST "$Q/collections/docs_v1/points/search" -H "$H" \
  -d '{"vector":[1.5,0],"limit":2,"with_payload":true}' | jq -c '.result'

echo "=== [10] 可退 2：索引换版用别名切换，异常时切回 ==="
echo "-- 新建 docs_v2（模拟新版 embedding + 新增 id=9）"
req PUT /collections/docs_v2 '{"vectors":{"size":2,"distance":"Euclid"}}'
req PUT '/collections/docs_v2/points?wait=true' '{"points":[
 {"id":1,"vector":[1,0],"payload":{"tenant":"t1","text":"手机电池不耐用，想买充电宝"}},
 {"id":5,"vector":[3.5,0],"payload":{"tenant":"t2","text":"咖啡豆 中度烘焙"}},
 {"id":9,"vector":[1.4,0],"payload":{"tenant":"t1","text":"新版补充：快充规格"}}
]}'
echo "-- 别名 docs_current 指向 docs_v1"
req POST /collections/aliases '{"actions":[{"create_alias":{"collection_name":"docs_v1","alias_name":"docs_current"}}]}'
curl -sS -X POST "$Q/collections/docs_current/points/search" -H "$H" \
  -d '{"vector":[1.5,0],"limit":2,"with_payload":true}' | jq -c '.result'
echo "-- 切到 docs_v2：top-1 变成 id=9"
req POST /collections/aliases '{"actions":[
 {"delete_alias":{"alias_name":"docs_current"}},
 {"create_alias":{"collection_name":"docs_v2","alias_name":"docs_current"}}
]}'
curl -sS -X POST "$Q/collections/docs_current/points/search" -H "$H" \
  -d '{"vector":[1.5,0],"limit":2,"with_payload":true}' | jq -c '.result'
echo "-- 发现异常，别名切回 docs_v1：top-1 恢复 id=1"
req POST /collections/aliases '{"actions":[
 {"delete_alias":{"alias_name":"docs_current"}},
 {"create_alias":{"collection_name":"docs_v1","alias_name":"docs_current"}}
]}'
curl -sS -X POST "$Q/collections/docs_current/points/search" -H "$H" \
  -d '{"vector":[1.5,0],"limit":2,"with_payload":true}' | jq -c '.result'
echo "-- 当前别名指向"
curl -sS "$Q/aliases" | jq -c '.result.aliases'