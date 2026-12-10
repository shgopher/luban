#!/usr/bin/env bash
# 49.5 登录态与令牌生命周期：生产版一键复跑
#
# 依赖：Redis 8.x（本机 /opt/homebrew/bin/redis-server）、Go 1.21+、首次联网拉 go-redis v9.7.0
# 用法：bash verify.sh
set -u
BASE="$(cd "$(dirname "$0")" && pwd)"
PROD="$BASE/prod"

PORT=6390
OUT="$BASE/prod/REPORT-prod.txt"

say() { printf '\n===== %s =====\n' "$1"; }

start_redis() {
  redis-server --port "$PORT" --daemonize yes --save '' --appendonly no
  sleep 0.5
}

redis-cli -p "$PORT" PING >/dev/null 2>&1 || start_redis

: > "$OUT"

say "0. 环境"
{
  redis-cli -p "$PORT" INFO server | grep -E 'redis_version'
  go version
  grep go-redis "$PROD/go.mod"
} | tee -a "$OUT"

say "1. 主流程：登录 → 轮转 → 弱网重试 → 超期重放 → 整族撤销 → 三种撤销"
( cd "$PROD" && go run . 2>&1 | tee -a "$OUT" )

say "2. 严格模式（宽限期=0）：弱网重试被误杀，同时就是回滚开关"
( cd "$PROD" && go run . -grace 0 2>&1 | sed -n '1,12p' | tee -a "$OUT" )

say "3. 撤销列表能不能扛住重启：Redis 不落盘时，黑名单随进程消失"
( cd "$PROD" && go run . -mode restart-check 2>&1 | tail -2 | tee -a "$OUT" )
redis-cli -p "$PORT" SHUTDOWN NOSAVE >/dev/null 2>&1
start_redis
{
  echo -n "重启后 EXISTS revoked:jti:probe = "
  redis-cli -p "$PORT" EXISTS revoked:jti:probe
  echo -n "重启后 DBSIZE = "
  redis-cli -p "$PORT" DBSIZE
} | tee -a "$OUT"

say "4. 数据竞争检查（-race）：原理版并发轮转与生产版 Lua 路径"
( cd "$BASE/principle" && go run -race . 2>&1 | tail -3 ) | tee -a "$OUT"
( cd "$PROD" && go run -race . 2>&1 | sed -n '10,12p' ) | tee -a "$OUT"

say "5. 收尾"
redis-cli -p "$PORT" SHUTDOWN NOSAVE >/dev/null 2>&1
echo "临时 Redis 已关闭；完整输出见 $OUT"
