#!/usr/bin/env bash
# 生产版一条龙：起 Marquez → 解析 SQL → 发血缘事件 → 查影响面 → 演示两条失败路径。
# 单个步骤可以单独跑：./run.sh q1 / f1 / reset ...
set -euo pipefail
cd "$(dirname "$0")"

PY=${PY:-python3}
API=http://127.0.0.1:15000/api/v1
NS='hive://prod'

up() {
  echo "## 起 Marquez（15000 API / 15001 admin）"
  docker compose up -d --wait
  # 健康检查通过之后，第一条请求仍可能撞上 JVM 预热，先敲一次热身
  for i in $(seq 1 30); do
    if curl -s -o /dev/null --max-time 2 "$API/namespaces"; then return 0; fi
    sleep 2
  done
  echo "API 没起来，看 docker compose logs api" >&2
  return 1
}

parse() {
  echo "## 解析 SQL：7 个任务拆成列级边"
  ( cd ../parse && $PY lineage_sqlglot.py ../sql/0*.sql )
}

emit() {
  echo "## 发事件：每个任务一条 START + 一条 COMPLETE"
  ( cd emit && go run . -file ../../parse/edges.json -ns "$NS" )
}

q1() {
  echo "## 表级影响面：改 ods.ods_orders 下游有哪些"
  ( cd query && go run . -mode=table -node=ods.ods_orders -ns "$NS" )
}

q2() {
  echo "## 列级追源：ads.ads_report.gmv 从哪来"
  ( cd query && go run . -mode=trace -node=ads.ads_report.gmv -ns "$NS" )
}

q3() {
  echo "## 列级追源：ads.ads_bi_daily.gmv 从哪来（同名不同源）"
  ( cd query && go run . -mode=trace -node=ads.ads_bi_daily.gmv -ns "$NS" )
}

q5() {
  echo "## 列级断链：ads.ads_yesterday 是用 SELECT * 建的"
  ( cd query && go run . -mode=trace -node=ads.ads_yesterday.gmv -ns "$NS" )
}

q4() {
  echo "## 列级影响面：改 ods.ods_orders.refund_amount"
  ( cd query && go run . -mode=cols -node=ods.ods_orders.refund_amount -ns "$NS" )
}

f1() {
  echo "## 失败路径一：两条流水线用了不同的 namespace"
  ( cd emit && go run . -file ../../parse/edges.json -ns 'hive://staging' -only dws.dws_sales )
  ( cd query && go run . -mode=table -node=ods.ods_orders -ns "$NS" )
}

f2() {
  echo "## 失败路径二：只发 START 不发 COMPLETE"
  ( cd emit && go run . -file ../../parse/edges.json -ns "$NS" -only ads.ads_report -start-only ads.ads_report )
  printf 'ads.ads_report 的最近一次运行：'
  curl -s "$API/namespaces/hive%3A%2F%2Fprod/jobs/ads.ads_report" | jq -r '.latestRun.state + " / startedAt=" + (.latestRun.startedAt // "null") + " / endedAt=" + (.latestRun.endedAt // "null")'
}

reset() {
  echo "## 重置：清库、重起、重发一遍干净事件"
  docker compose down -v
  up
  emit
}

case "${1:-all}" in
  up|parse|emit|q1|q2|q3|q4|q5|f1|f2|reset) "$1" ;;
  all)
    reset
    parse
    emit
    q1; q2; q3; q4; q5
    f1
    f2
    echo "## 演示完，恢复干净的图"
    reset
    ;;
  *) echo "用法: ./run.sh [all|up|parse|emit|q1..q5|f1|f2|reset]"; exit 1 ;;
esac
