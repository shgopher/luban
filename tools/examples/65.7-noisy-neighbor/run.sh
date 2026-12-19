#!/usr/bin/env bash
# 65.7 噪声邻居与租户级可观测性 一键复现：原理版（纯 Go）+ 生产版（Go 指标服务 + Prometheus v2.55.1）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p raw

SVC=luban657-svc
PROM=luban657-prom
SHARED=/tmp/luban657-shared
mkdir -p "$SHARED"
GO=(docker run --rm --add-host host.docker.internal:host-gateway -v "$DIR:/src" -v "$SHARED:/shared" -w /src -e GOCACHE=/shared/gocache golang:1.27.1-bookworm)

cleanup() {
  docker rm -f "$SVC" "$PROM" >/dev/null 2>&1 || true
  rm -rf "$SHARED"
}
trap cleanup EXIT

echo "[1/5] 原理版：纯 Go 离散事件仿真"
"${GO[@]}" bash -c 'go version; gofmt -l principle; go vet ./principle && go run ./principle' \
  > raw/01-principle.txt 2>&1

echo "[2/5] 编译生产版指标服务（一次编译，serve 与压测共用同一个二进制）"
"${GO[@]}" bash -c 'gofmt -l prod; go vet ./prod && go build -o /shared/svc ./prod' > raw/00-build.txt 2>&1

{
  echo "== 环境 =="
  uname -srm
  docker version --format 'Docker {{.Server.Version}}'
  echo -n "Go: "; "${GO[@]}" go version
  echo -n "Prometheus: "; docker run --rm prom/prometheus:v2.55.1 --version | head -1
} > raw/00-env.txt 2>&1

echo "[3/5] 启动指标服务与 Prometheus"
docker rm -f "$SVC" "$PROM" >/dev/null 2>&1 || true
docker run -d --name "$SVC" -p 127.0.0.1:18080:18080 \
  -v "$SHARED:/shared" golang:1.27.1-bookworm /shared/svc -mode=serve >/dev/null
for i in $(seq 1 30); do
  curl -sf http://127.0.0.1:18080/metrics >/dev/null 2>&1 && break
  sleep 1
done

docker run -d --name "$PROM" -p 127.0.0.1:19090:9090 --add-host host.docker.internal:host-gateway \
  -v "$DIR/prod/prometheus.yml:/etc/prometheus/prometheus.yml:ro" \
  -v "$DIR/prod/rules.yml:/etc/prometheus/rules.yml:ro" \
  prom/prometheus:v2.55.1 \
  --config.file=/etc/prometheus/prometheus.yml \
  --storage.tsdb.path=/tmp/prom-data \
  --web.listen-address=:9090 >/dev/null
for i in $(seq 1 30); do
  curl -sf http://127.0.0.1:19090/-/ready >/dev/null 2>&1 && break
  sleep 1
done
sleep 3

echo "[4/5] 阶段 A：不隔离（quota=off），t-001 突发冲击共享池"
curl -s "http://127.0.0.1:18080/admin?quota=0&userlabel=0" >/dev/null
sleep 1
T0=$(date +%s)
"${GO[@]}" /shared/svc -mode=load -base http://host.docker.internal:18080 -phase=A -secs=15 >/dev/null 2>&1
MID=$((T0 + 10))
{
  echo "== 阶段 A：quota=off（无租户隔离），15s 压测，取第 10s 的 10s 窗口 =="
  python3 prod/query.py "$MID"
  echo "  -- 告警规则状态（/api/v1/rules）--"
  curl -s http://127.0.0.1:19090/api/v1/rules | python3 -c '
import json,sys
for g in json.load(sys.stdin)["data"]["groups"]:
    for r in g["rules"]:
        if r["type"]=="alerting":
            print("    %s state=%s" % (r["name"], r["state"]))
'
} > raw/02-phaseA.txt 2>&1

echo "[4/5] 阶段 B：打开租户配额与限流（quota=on），同样压测"
curl -s "http://127.0.0.1:18080/admin?quota=1" >/dev/null
sleep 3
T1=$(date +%s)
"${GO[@]}" /shared/svc -mode=load -base http://host.docker.internal:18080 -phase=B -secs=15 >/dev/null 2>&1
MIDB=$((T1 + 10))
{
  echo "== 阶段 B：quota=on（t-001 并发 2 / 10 rps，t-002 t-003 并发 3 / 50 rps），同样 15s 压测，取第 10s 的 10s 窗口 =="
  python3 prod/query.py "$MIDB"
  echo "  -- 告警规则状态（/api/v1/rules）--"
  curl -s http://127.0.0.1:19090/api/v1/rules | python3 -c '
import json,sys
for g in json.load(sys.stdin)["data"]["groups"]:
    for r in g["rules"]:
        if r["type"]=="alerting":
            print("    %s state=%s" % (r["name"], r["state"]))
'
  echo "  -- 429 拒绝计数（t-001 被限流，其他租户没有被限流）--"
  curl -s http://127.0.0.1:18080/metrics | grep 'status="429"' || true
} > raw/03-phaseB.txt 2>&1

echo "[5/5] 高基数标签反例与回滚"
curl -s "http://127.0.0.1:18080/admin?userlabel=1" >/dev/null
"${GO[@]}" /shared/svc -mode=cardload -base http://host.docker.internal:18080 -secs=4 >/dev/null 2>&1
sleep 3
{
  echo "== 高基数反例：把 user_id 放进标签（500 个用户） =="
  echo -n "  /metrics 中 tenant_user_requests_total 序列数: "
  curl -s http://127.0.0.1:18080/metrics | grep -c '^tenant_user_requests_total{' || true
  echo -n "  Prometheus TSDB head_series 总数: "
  curl -s http://127.0.0.1:19090/api/v1/status/tsdb | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["headStats"]["numSeries"])'
  echo -n "  关闭标签并回滚配额后 /admin: "
  curl -s "http://127.0.0.1:18080/admin?userlabel=0&quota=0"
  echo "  回滚说明：quota=0 关闭租户限额只保留共享池；userlabel=0 停止发射 user 标签"
  echo -n "  服务容器状态: "; docker ps --filter name=$SVC --format '{{.Status}}'
  echo "  -- 服务日志末尾 --"; docker logs "$SVC" 2>&1 | tail -5 || true
} > raw/04-cardinality-rollback.txt 2>&1

echo "完成：raw/00-env.txt … raw/04-cardinality-rollback.txt；容器已删除"
