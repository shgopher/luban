#!/usr/bin/env bash
set -euo pipefail
C="curl --noproxy '*' -sS"
S=http://127.0.0.1:18081
payload() { python3 -c 'import json,sys; print(json.dumps({"schema": open(sys.argv[1]).read()}))' "$1"; }
post_schema() {
  local subject=$1 file=$2
  $C -w '\nHTTP %{http_code}\n' -X POST -H 'Content-Type: application/vnd.schemaregistry.v1+json' \
    --data "$(payload "$file")" "$S/subjects/$subject/versions"
}
check_compat() {
  local subject=$1 file=$2
  $C -w '\nHTTP %{http_code}\n' -X POST -H 'Content-Type: application/vnd.schemaregistry.v1+json' \
    --data "$(payload "$file")" "$S/compatibility/subjects/$subject/versions/latest"
}

echo "=== 1) 初始配置与注册 v1 ==="
echo -n "GET /config => "; $C "$S/config"; echo
echo "PUT /config/orders-value BACKWARD =>"; $C -X PUT -H 'Content-Type: application/vnd.schemaregistry.v1+json' --data '{"compatibility":"BACKWARD"}' "$S/config/orders-value"; echo
echo "[register v1]"; post_schema orders-value v1.avsc

echo
echo "=== 2) BACKWARD 兼容：加一个有默认值的字段 currency（允许） ==="
echo "[register v2_default]"; post_schema orders-value v2_default.avsc
echo "GET /subjects/orders-value/versions => "; $C "$S/subjects/orders-value/versions"; echo
echo "GET /schemas/ids/2 => "; $C "$S/schemas/ids/2" | python3 -c 'import json,sys; d=json.load(sys.stdin); print("schema id=2 schema="+d["schema"][:120]+"...")'

echo
echo "=== 3) BACKWARD 不兼容：新增无默认值的必填字段 note（应被 409 拒绝） ==="
echo "[compatibility check v3_required]"; check_compat orders-value v3_required.avsc
echo "[register v3_required]"; post_schema orders-value v3_required.avsc

echo
echo "=== 4) 切换到 FORWARD：同样的「新增无默认值字段 note」变成兼容 ==="
echo "PUT /config/orders-value FORWARD =>"; $C -X PUT -H 'Content-Type: application/vnd.schemaregistry.v1+json' --data '{"compatibility":"FORWARD"}' "$S/config/orders-value"; echo
echo "[compatibility check v3_required under FORWARD]"; check_compat orders-value v3_required.avsc
echo "[register v3_required under FORWARD]"; post_schema orders-value v3_required.avsc
echo "GET /subjects/orders-value/versions => "; $C "$S/subjects/orders-value/versions"; echo

echo
echo "=== 5) FORWARD 不兼容：删除一个旧消费者还需要且无默认值的字段 amount（应被 409 拒绝） ==="
echo "[compatibility check v4_remove_amount under FORWARD]"; check_compat orders-value v4_remove_amount.avsc
echo "[register v4_remove_amount under FORWARD]"; post_schema orders-value v4_remove_amount.avsc

echo
echo "=== 6) 已有 schema 重复注册：返回已有 id（幂等） ==="
echo "[register v1 again under FORWARD? 先切回 BACKWARD 再注册 v2_default]"
$C -X PUT -H 'Content-Type: application/vnd.schemaregistry.v1+json' --data '{"compatibility":"BACKWARD"}' "$S/config/orders-value" >/dev/null
post_schema orders-value v2_default.avsc

echo
echo "=== 7) JSON Schema 也注册一个 subject（schemaType=JSON，加可选字段兼容） ==="
JS1='{"type":"object","properties":{"orderId":{"type":"string"}},"required":["orderId"]}'
JS2='{"type":"object","properties":{"orderId":{"type":"string"},"channel":{"type":"string"}},"required":["orderId"]}'
echo "[JSON v1]"; $C -w '\nHTTP %{http_code}\n' -X POST -H 'Content-Type: application/vnd.schemaregistry.v1+json' \
  --data "$(python3 -c 'import json,sys; print(json.dumps({"schemaType":"JSON","schema":sys.argv[1]}))' "$JS1")" "$S/subjects/orders-json-value/versions"
echo "[JSON v2 add optional channel]"; $C -w '\nHTTP %{http_code}\n' -X POST -H 'Content-Type: application/vnd.schemaregistry.v1+json' \
  --data "$(python3 -c 'import json,sys; print(json.dumps({"schemaType":"JSON","schema":sys.argv[1]}))' "$JS2")" "$S/subjects/orders-json-value/versions"
echo "[JSON 切换 FORWARD 后再加可选字段 channel]"
echo -n "PUT /config/orders-json-value FORWARD => "; $C -X PUT -H 'Content-Type: application/vnd.schemaregistry.v1+json' --data '{"compatibility":"FORWARD"}' "$S/config/orders-json-value"; echo
$C -w '\nHTTP %{http_code}\n' -X POST -H 'Content-Type: application/vnd.schemaregistry.v1+json' \
  --data "$(python3 -c 'import json,sys; print(json.dumps({"schemaType":"JSON","schema":sys.argv[1]}))' "$JS2")" "$S/subjects/orders-json-value/versions"
echo "GET /subjects => "; $C "$S/subjects"; echo
