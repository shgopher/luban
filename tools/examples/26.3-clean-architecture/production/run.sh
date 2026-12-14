#!/usr/bin/env bash
# 26.3 生产版一键复跑。前置：MySQL 8.0.46 在 ${MYSQL_PORT} 监听、通知网关在 28081 监听。
# 只写/删本演示的 A% 订单，不动任何表结构、不动别人的数据。
set -u
HERE="$(cd "$(dirname "$0")" && pwd)"
PORT="${MYSQL_PORT:-56398}"
GW="${GW_ADDR:-http://127.0.0.1:28081}"
DSN="${DSN:-root:example@tcp(127.0.0.1:${PORT})/clean263?charset=utf8mb4&parseTime=True&loc=Local}"

# 清掉健康检查留下的探针行，让落盘只反映本次用例。
: > "${GW_SPOOL:-/tmp/clean263-paid-events.log}"

echo "===== 0. 版本 ====="
go version

echo "===== 1. 原理版依赖方向（entity 只 import 标准库）====="
(cd "$HERE/../principle" && for p in entity usecase adapter; do
  printf '%s -> ' "$p"
  go list -f '{{join .Imports ","}}' ./$p | tr ',' ' '
done)

echo "===== 2. vet ====="
(cd "$HERE" && go vet ./... && echo "vet=ok")

echo "===== 3. dry-run（清空后应为 0 行）====="
/tmp/clean263-prod -dsn "$DSN" -reset
/tmp/clean263-prod -dsn "$DSN" -dry-run

echo "===== 4. 完整用例套件 ====="
/tmp/clean263-prod -dsn "$DSN" -gateway "$GW"

echo "===== 5. 通知网关落盘（A1009 因网关 500 不应出现）====="
cat "${GW_SPOOL:-/tmp/clean263-paid-events.log}"

echo "===== 6. 数据库落库状态（A1009 支付仍 PAID，证明通知失败不回滚）====="
docker exec "${MYSQL_CONTAINER:-luban263-mysql-v2}" mysql -uroot -pexample clean263 \
  -e "SELECT id,amount,status FROM orders_263 ORDER BY id;"

echo "===== 7. 错误 DSN 退出码 ====="
/tmp/clean263-prod -dsn "root:wrong@tcp(127.0.0.1:${PORT})/clean263?charset=utf8mb4&parseTime=True&loc=Local" 2>&1
echo "rc=$?"

echo "===== 8. 可退 ====="
/tmp/clean263-prod -dsn "$DSN" -reset
/tmp/clean263-prod -dsn "$DSN" -dry-run
