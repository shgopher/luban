#!/bin/sh
# 55.5 生产版：三道门一次性检查。任一道失败，脚本返回非零。
set -u
cd "$(dirname "$0")"
fail=0

echo "== 1/3 Protobuf: buf breaking =="
if docker run --rm -v "$PWD:/work" -w /work/proto/safe bufbuild/buf:1.50.1 breaking --against ../old; then
  echo "PROTO_SAFE=OK"
else
  echo "PROTO_SAFE=FAIL"
  fail=1
fi
if docker run --rm -v "$PWD:/work" -w /work/proto/new bufbuild/buf:1.50.1 breaking --against ../old; then
  echo "PROTO_NEW=OK"
else
  echo "PROTO_NEW=FAIL(exit=$?)"
  fail=1
fi

echo "== 2/3 OpenAPI: openapi-diff =="
if docker run --rm -v "$PWD:/work" -w /work openapitools/openapi-diff:2.1.7 \
  openapi/old.yaml openapi/safe.yaml --fail-on-incompatible >/tmp/ci555_api_safe; then
  echo "API_SAFE=OK"
else
  echo "API_SAFE=FAIL"
  fail=1
fi
if docker run --rm -v "$PWD:/work" -w /work openapitools/openapi-diff:2.1.7 \
  openapi/old.yaml openapi/new.yaml --fail-on-incompatible >/tmp/ci555_api_new; then
  echo "API_NEW=OK"
else
  echo "API_NEW=FAIL(exit=$?)"
  fail=1
fi

echo "== 3/3 Event schema: registry ccompat =="
BASE="${REG_BASE:-http://127.0.0.1:28081/apis/ccompat/v7}"
code=$(jq -Rs '{schema:.}' schema/order-event-v2-fixed.avsc | curl -s -o /tmp/ci555_reg -w '%{http_code}' \
  -X POST "$BASE/subjects/order-value/versions" \
  -H 'Content-Type: application/vnd.schemaregistry.v1+json' -d @-)
echo "REG_FIXED_HTTP=$code $(cat /tmp/ci555_reg)"
[ "$code" = 200 ] || fail=1

echo "CI_FAIL=$fail"
exit "$fail"