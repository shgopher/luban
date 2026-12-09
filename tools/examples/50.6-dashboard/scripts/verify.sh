#!/usr/bin/env bash
# 一键复核：设计规则 → JSON → provisioning → 逐格查询。
set -euo pipefail
cd "$(dirname "$0")/.."

export GOCACHE=$PWD/.cache/gobuild
if [ -z "${GOMODCACHE:-}" ] && [ -d "$PWD/../50.5-alerting/.cache/gomodcache" ]; then
  export GOMODCACHE="$PWD/../50.5-alerting/.cache/gomodcache"
fi
export GOFLAGS=-mod=mod
go build -o .cache/gen ./gen
go build -o .cache/service ./service

echo "== 1. 设计规则与生成（正常场景） =="
./.cache/gen -scene oncall -out grafana/dashboards/oncall.json
./.cache/gen -scene service -out grafana/dashboards/service.json

echo
echo "== 2. 反例：9 条设计违规必须被拦下 =="
if ./.cache/gen -demo bad; then
  echo "错误：反例没有被拦下"
  exit 1
fi

echo
echo "== 3. Prometheus 规则与单测 =="
docker run --rm -v "$PWD/prometheus:/etc/prometheus" --entrypoint promtool \
  prom/prometheus:v3.5.0 check rules /etc/prometheus/rules.yml
docker run --rm -v "$PWD/prometheus:/etc/prometheus" --entrypoint promtool \
  prom/prometheus:v3.5.0 test rules /etc/prometheus/rules_test.yml

echo
echo "== 4. Grafana 里的看板 =="
curl -s "localhost:3000/api/search?query=" | python3 -c \
  'import json,sys; print([x["title"] for x in json.load(sys.stdin) if x["type"]=="dash-db"])'

echo
echo "== 5. 逐格查询（真实返回） =="
python3 scripts/verify_panels.py grafana/dashboards/oncall.json
python3 scripts/verify_panels.py grafana/dashboards/service.json
