#!/usr/bin/env bash
# 对运行中的 Superset 走一遍最小数据链路：登录 → 建库 → 建数据集 → 建图 → 取数
# 用法：bash api_demo.sh http://127.0.0.1:18088
set -u
BASE="${1:-http://127.0.0.1:18088}"
JAR="$(mktemp)"
trap 'rm -f "$JAR" "$JAR.csrf"' EXIT

post_json() { # $1=path $2=json $3=extra header(optional)
  if [ -n "${3:-}" ]; then
    curl -s -b "$JAR" -c "$JAR" -H "Content-Type: application/json" -H "Authorization: Bearer $TOKEN" -H "$3" \
      -o /tmp/luban596_body -w '%{http_code}' -X POST "$BASE$1" -d "$2"
  else
    curl -s -b "$JAR" -c "$JAR" -H "Content-Type: application/json" -H "Authorization: Bearer $TOKEN" \
      -o /tmp/luban596_body -w '%{http_code}' -X POST "$BASE$1" -d "$2"
  fi
}

echo "--- GET /health ---"
curl -s -o /tmp/luban596_body -w 'http_code=%{http_code}\n' "$BASE/health"; cat /tmp/luban596_body; echo
echo "--- GET /login/ ---"
curl -s -o /dev/null -w 'http_code=%{http_code}\n' "$BASE/login/"

echo "--- POST /api/v1/security/login ---"
code=$(curl -s -c "$JAR" -H 'Content-Type: application/json' -o /tmp/luban596_body -w '%{http_code}' \
  -X POST "$BASE/api/v1/security/login" \
  -d '{"username":"admin","password":"admin","provider":"db","refresh":true}')
TOKEN=$(jq -r '.access_token // empty' /tmp/luban596_body)
echo "http_code=$code token_len=${#TOKEN}"

echo "--- GET /api/v1/security/csrf_token/ ---"
csrf_code=$(curl -s -b "$JAR" -c "$JAR" -H "Authorization: Bearer $TOKEN" -o /tmp/luban596_body -w '%{http_code}' \
  "$BASE/api/v1/security/csrf_token/")
CSRF=$(jq -r '.result // empty' /tmp/luban596_body)
echo "http_code=$csrf_code csrf_len=${#CSRF}"

echo "--- 失败路径：建库只带 Bearer、不带 CSRF ---"
code=$(post_json /api/v1/database/ '{"database_name":"dora_pg","sqlalchemy_uri":"postgresql+psycopg2://superset:superset@luban596-pg:5432/analytics"}')
echo "http_code=$code"; cat /tmp/luban596_body; echo

echo "--- POST /api/v1/database/ （带 CSRF） ---"
code=$(post_json /api/v1/database/ '{"database_name":"dora_pg","sqlalchemy_uri":"postgresql+psycopg2://superset:superset@luban596-pg:5432/analytics"}' "X-CSRFToken: $CSRF")
DBID=$(jq -r '.id // empty' /tmp/luban596_body)
echo "http_code=$code id=$DBID"
jq -c '{id, result: {database_name: .result.database_name, backend: .result.backend}}' /tmp/luban596_body 2>/dev/null || head -c 300 /tmp/luban596_body

echo "--- POST /api/v1/dataset/ ---"
code=$(post_json /api/v1/dataset/ "{\"database\":$DBID,\"schema\":\"public\",\"table_name\":\"dora_metrics\"}" "X-CSRFToken: $CSRF")
DSID=$(jq -r '.id // empty' /tmp/luban596_body)
echo "http_code=$code id=$DSID"
jq -c '{id, table_name: .result.table_name, columns: [.result.columns[].column_name]}' /tmp/luban596_body 2>/dev/null || head -c 300 /tmp/luban596_body

echo "--- POST /api/v1/chart/ ---"
CHART_PAYLOAD="{\"slice_name\":\"DORA 每日部署次数与交付周期\",\"datasource_id\":$DSID,\"datasource_type\":\"table\",\"viz_type\":\"table\",\"params\":\"{\\\"datasource\\\":\\\"${DSID}__table\\\",\\\"viz_type\\\":\\\"table\\\",\\\"query_mode\\\":\\\"raw\\\",\\\"all_columns\\\":[\\\"day\\\",\\\"deploys\\\",\\\"lead_time_hours\\\"],\\\"order_by_cols\\\":[\\\"[\\\\\\\"day\\\\\\\", true]\\\"]}\"}"
code=$(post_json /api/v1/chart/ "$CHART_PAYLOAD" "X-CSRFToken: $CSRF")
CHID=$(jq -r '.id // empty' /tmp/luban596_body)
echo "http_code=$code id=$CHID"

echo "--- GET /api/v1/chart/$CHID ---"
code=$(curl -s -b "$JAR" -H "Authorization: Bearer $TOKEN" -o /tmp/luban596_body -w '%{http_code}' "$BASE/api/v1/chart/$CHID")
echo "http_code=$code"
jq -c '{id: .result.id, slice_name: .result.slice_name, viz_type: .result.viz_type, datasource_id: .result.datasource_id}' /tmp/luban596_body

echo "--- POST /api/v1/chart/data ---"
QCTX="{\"datasource\":{\"id\":$DSID,\"type\":\"table\"},\"force\":false,\"queries\":[{\"columns\":[\"day\",\"deploys\",\"lead_time_hours\"],\"metrics\":[],\"orderby\":[[\"day\",true]],\"row_limit\":100,\"is_timeseries\":false,\"filters\":[],\"extras\":{\"having\":\"\",\"where\":\"\"}}],\"result_format\":\"json\",\"result_type\":\"full\"}"
code=$(post_json /api/v1/chart/data "$QCTX" "X-CSRFToken: $CSRF")
echo "http_code=$code"
jq -c '{status: .result[0].status, rowcount: .result[0].rowcount, query: .result[0].query, data: .result[0].data}' /tmp/luban596_body