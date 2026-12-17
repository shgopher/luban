#!/usr/bin/env bash
# 45.7 实验：快照恢复 + 角色/用户/API Key。前置：bash setup.sh
set -uo pipefail
cd "$(dirname "$0")"
ES=https://127.0.0.1:9201
AUTH='elastic:LubanPass123!'
s(){ printf '\n===== %s =====\n' "$1"; }
c(){ printf '\n$ %s\n' "$1"; sh -c "$1"; printf '\n'; }
E(){ printf "curl -k --noproxy '*' -sS -u '%s' $ES%s" "$AUTH" "$1"; }

s '安全默认：不带凭据请求 401，明文 HTTP 连不上'
c "curl -k --noproxy '*' -sS -i $ES/ | head -12"
c "curl --noproxy '*' -sS -i http://127.0.0.1:9201/ 2>&1 | head -5"

s '建数据：orders 索引 3 条'
c "$(E /orders) -X PUT -H 'Content-Type: application/json' -d '{\"settings\":{\"number_of_shards\":1,\"number_of_replicas\":0}}'"
c "$(E '/orders/_bulk?refresh=true') -X POST -H 'Content-Type: application/x-ndjson' --data-binary \$'{\"index\":{\"_id\":\"1\"}}\\n{\"order_id\":\"o1\",\"amount\":100}\\n{\"index\":{\"_id\":\"2\"}}\\n{\"order_id\":\"o2\",\"amount\":200}\\n{\"index\":{\"_id\":\"3\"}}\\n{\"order_id\":\"o3\",\"amount\":300}\\n' | python3 -c 'import sys,json; d=json.load(sys.stdin); print(\"errors=\", d[\"errors\"])'"
c "$(E '/orders/_count')"

s '快照：注册 fs 仓库 → 验证 → 建快照'
c "$(E /_snapshot/backup_repo) -X PUT -H 'Content-Type: application/json' -d '{\"type\":\"fs\",\"settings\":{\"location\":\"/backup\"}}'"
c "curl -k --noproxy '*' -sS -u '$AUTH' -X POST $ES/_snapshot/backup_repo/_verify | python3 -m json.tool"
c "$(E '/_snapshot/backup_repo/snap-1?wait_for_completion=true') -X PUT -H 'Content-Type: application/json' -d '{\"indices\":\"orders\",\"include_global_state\":false}' | python3 -c 'import sys,json; d=json.load(sys.stdin)[\"snapshot\"]; print(\"state=\", d[\"state\"], \"indices=\", list(d[\"indices\"]), \"shards=\", d[\"shards\"])'"
c "$(E '/_snapshot/backup_repo/_all') | python3 -c 'import sys,json; [print(s[\"snapshot\"], s[\"state\"], list(s[\"indices\"])) for s in json.load(sys.stdin)[\"snapshots\"]]'"

s '误删后恢复：删索引 → 查 404 → restore → 数据回来了'
c "$(E /orders) -X DELETE"
c "$(E '/orders/_count') | python3 -m json.tool"
c "$(E '/_snapshot/backup_repo/snap-1/_restore?wait_for_completion=true') -X POST -H 'Content-Type: application/json' -d '{}' | python3 -m json.tool"
c "$(E '/orders/_count')"
c "$(E '/_cat/indices/orders?v&h=index,health,docs.count,store.size')"

s '角色与用户：只读 orders*，看不到 secret'
c "$(E /_security/role/orders_reader) -X PUT -H 'Content-Type: application/json' -d '{\"indices\":[{\"names\":[\"orders*\"],\"privileges\":[\"read\",\"view_index_metadata\"]}]}' | python3 -m json.tool"
c "$(E /_security/user/reader) -X PUT -H 'Content-Type: application/json' -d '{\"password\":\"ReaderPass123!\",\"roles\":[\"orders_reader\"]}' | python3 -m json.tool"
c "$(E /secret) -X PUT -H 'Content-Type: application/json' -d '{\"settings\":{\"number_of_shards\":1,\"number_of_replicas\":0}}'"
c "$(E '/secret/_doc/1?refresh=true') -X PUT -H 'Content-Type: application/json' -d '{\"value\":\"top-secret\"}'"
c "curl -k --noproxy '*' -sS -u 'reader:ReaderPass123!' '$ES/orders/_count'"
c "curl -k --noproxy '*' -sS -u 'reader:ReaderPass123!' '$ES/secret/_search' | python3 -c 'import sys,json; e=json.load(sys.stdin)[\"error\"]; print(e[\"type\"], \"-\", e[\"reason\"])'"
c "curl -k --noproxy '*' -sS -u 'reader:ReaderPass123!' -X DELETE '$ES/orders/_doc/1' | python3 -c 'import sys,json; e=json.load(sys.stdin)[\"error\"]; print(e[\"type\"], \"-\", e[\"reason\"])'"

s 'API Key：给 reader 发一把只读 key，再访问 secret 仍被拒'
KEYJSON=$(curl -k --noproxy '*' -sS -u "$AUTH" -X POST "$ES/_security/api_key" -H 'Content-Type: application/json' -d '{"name":"reader-report","role_descriptors":{"orders_reader_api":{"cluster":[],"indices":[{"names":["orders*"],"privileges":["read","view_index_metadata"]}]}}}')
echo "$KEYJSON" | python3 -c 'import sys,json; d=json.load(sys.stdin); print({k:d[k] for k in ("id","name","expiration") if k in d})'
APIKEY=$(echo "$KEYJSON" | python3 -c 'import sys,json,base64; d=json.load(sys.stdin); print(base64.b64encode((d["id"]+":"+d["api_key"]).encode()).decode())')
c "curl -k --noproxy '*' -sS -H 'Authorization: ApiKey $APIKEY' '$ES/orders/_count'"
c "curl -k --noproxy '*' -sS -H 'Authorization: ApiKey $APIKEY' '$ES/secret/_search' | python3 -c 'import sys,json; e=json.load(sys.stdin)[\"error\"]; print(e[\"type\"], \"-\", e[\"reason\"])'"
