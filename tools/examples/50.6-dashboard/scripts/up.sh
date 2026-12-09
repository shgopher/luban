#!/usr/bin/env bash
# 起一整套：3 个服务实例 + Prometheus 3.5.0 + Grafana 11.3.0。
set -euo pipefail
cd "$(dirname "$0")/.."

export GOCACHE=$PWD/.cache/gobuild
# 复用 50.5 示例包已下载的依赖（本仓库实测环境用）；没有就走 Go 默认缓存
if [ -z "${GOMODCACHE:-}" ] && [ -d "$PWD/../50.5-alerting/.cache/gomodcache" ]; then
  export GOMODCACHE="$PWD/../50.5-alerting/.cache/gomodcache"
fi
export GOFLAGS=-mod=mod
mkdir -p .cache/logs

go build -o .cache/service ./service
go build -o .cache/gen ./gen

# 生成看板：先过设计规则，再落盘
./.cache/gen -scene oncall -out grafana/dashboards/oncall.json
./.cache/gen -scene service -out grafana/dashboards/service.json

pkill -f 'service -addr :921' 2>/dev/null || true
sleep 1
for i in 0 1 2; do
  inst=$(printf "\\x$(printf %x $((97 + i)))")
  port=$((9210 + i))
  nohup ./.cache/service -addr ":$port" -instance "$inst" > ".cache/logs/service-$port.log" 2>&1 &
done

docker rm -f luban506-prom luban506-grafana >/dev/null 2>&1 || true
docker run -d --name luban506-prom -p 9090:9090 \
  -v "$PWD/prometheus:/etc/prometheus" \
  prom/prometheus:v3.5.0 \
  --config.file=/etc/prometheus/prometheus.yml \
  --storage.tsdb.path=/tmp/prom \
  --web.enable-lifecycle >/dev/null

docker run -d --name luban506-grafana -p 3000:3000 \
  -e GF_SECURITY_ADMIN_PASSWORD=luban \
  -e GF_AUTH_ANONYMOUS_ENABLED=true \
  -e GF_AUTH_ANONYMOUS_ORG_ROLE=Admin \
  -e GF_USERS_ALLOW_SIGN_UP=false \
  -v "$PWD/grafana/provisioning:/etc/grafana/provisioning" \
  -v "$PWD/grafana/dashboards:/var/lib/grafana/dashboards" \
  grafana/grafana:11.3.0 >/dev/null

for _ in $(seq 1 30); do
  curl -sf localhost:9090/-/ready >/dev/null && curl -sf localhost:3000/api/health >/dev/null && break
  sleep 1
done
echo "Grafana http://localhost:3000  (anonymous admin)，Prometheus http://localhost:9090"
