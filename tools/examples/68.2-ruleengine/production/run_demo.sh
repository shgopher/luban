#!/bin/sh
# 生产版演示脚本：可抄命令 + 预期演示的全部场景，真实输出直接打印到标准输出。
# 依赖：Go 1.27.1（容器 golang:1.27.1-bookworm）、curl。
set -eu
cd "$(dirname "$0")"
ADDR=127.0.0.1:18082
rm -f decisions.jsonl server.log
go build -o /tmp/ruleengine .
/tmp/ruleengine -rules rulesets/v1.json -log decisions.jsonl -addr "$ADDR" > server.log 2>&1 &
pid=$!
trap 'kill $pid 2>/dev/null || true' EXIT

i=0
while [ "$i" -lt 100 ]; do
  curl -sf "http://$ADDR/healthz" >/dev/null 2>&1 && break
  sleep 0.1
  i=$((i + 1))
done
cat server.log

Q_NORMAL='is_black=false&is_white=false&amount=60000&new_device=true&cnt_1h=0&amt_1h=0&foreign_ip=false&night=false&age_days=365&score=0.1'
Q_DIFF='is_black=false&is_white=false&amount=8000&new_device=true&cnt_1h=0&amt_1h=0&foreign_ip=false&night=false&age_days=365&score=0.1'
Q_MISSING='is_black=false&is_white=false&new_device=true&cnt_1h=0&amt_1h=0&foreign_ip=false&night=false&age_days=365&score=0.1'

echo "== 0 初始状态 =="
curl -s "http://$ADDR/admin/status"; echo

echo "== 1 正常决策：金额 60000、新设备 → 命中 R3 单笔超限，短路掉 R4 =="
curl -s "http://$ADDR/decide?$Q_NORMAL"; echo

echo "== 2 影子模式：载入 v2，只记录不生效（金额 8000、新设备）=="
curl -s -X POST "http://$ADDR/admin/shadow?file=rulesets/v2.json"; echo
curl -s "http://$ADDR/decide?$Q_DIFF"; echo

echo "== 3 热更新到 v2：同一请求从 pass 变成 verify =="
curl -s -X POST "http://$ADDR/admin/shadow"; echo
curl -s -X POST "http://$ADDR/admin/reload?file=rulesets/v2.json"; echo
curl -s "http://$ADDR/decide?$Q_DIFF"; echo

echo "== 4 失败路径一：坏规则集 v3（表达式写坏了）被拒绝，v2 继续生效 =="
curl -s -w "\nHTTP %{http_code}\n" -X POST "http://$ADDR/admin/reload?file=rulesets/bad_v3.json"
curl -s "http://$ADDR/admin/status"; echo

echo "== 5 失败路径二：请求缺 amount 字段 → 求值报错 → fail-closed 拒绝 =="
curl -s "http://$ADDR/decide?$Q_MISSING"; echo

echo "== 6 可退：回滚到上一版 v1，同一请求恢复 pass =="
curl -s -X POST "http://$ADDR/admin/rollback"; echo
curl -s "http://$ADDR/decide?$Q_DIFF"; echo

echo "== 7 决策日志 decisions.jsonl（全部决策）=="
cat decisions.jsonl