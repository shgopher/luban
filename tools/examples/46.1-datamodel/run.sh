#!/usr/bin/env bash
# 46.1 数据建模：生产层实验编排（真实 MySQL）。
#
#   ./run.sh up      # 起一个本地 MySQL（已有可用实例则复用）
#   ./run.sh demo    # 依次执行 sql/ 下的建表、装载、回溯、审计、反例
#   ./run.sh all     # up + demo
#   ./run.sh down    # 停掉本脚本起的实例
#
# 连接方式二选一：
#   1. 已有实例：export MYSQL_SOCKET=/path/to/mysql.sock（或 MYSQL_HOST/MYSQL_PORT/MYSQL_USER/MYSQL_PASSWORD）
#   2. 没有实例：./run.sh up 会在仓库 .cache/mysql461 下 init 一个数据目录（端口 3307，仅本机）
#
# 说明：Docker 路径在本机不可用（Docker Desktop 读凭据链失败：Keychain Error -67674），
# 因此本脚本走“本地 mysqld + 独立数据目录”，等价于容器里的一次性实例：跑完 ./run.sh down 删目录即可。
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
CACHE="${CACHE:-$ROOT/.cache/mysql461}"
SOCKET="${MYSQL_SOCKET:-$CACHE/mysql.sock}"
PORT="${MYSQL_PORT:-3307}"
DATADIR="$CACHE/data"
PIDFILE="$CACHE/mysqld.pid"
LOGFILE="$CACHE/err.log"
PYLIBS="${PYLIBS:-$ROOT/.cache/pylibs}"

log() { printf '\033[36m[46.1]\033[0m %s\n' "$*"; }

mysql_cli() { mysql --default-character-set=utf8mb4 -uroot -S "$SOCKET" "$@"; }

is_up() { mysql_cli -Nse "SELECT 1" >/dev/null 2>&1; }

up() {
  if is_up; then
    log "复用已在 $SOCKET 运行的 MySQL：$(mysql_cli -Nse 'SELECT VERSION()')"
    return 0
  fi
  if [ ! -d "$DATADIR/mysql" ]; then
    log "初始化数据目录 $DATADIR"
    mkdir -p "$DATADIR" "$CACHE/tmp"
    mysqld --initialize-insecure --datadir="$DATADIR" --basedir=/opt/homebrew/opt/mysql \
      --log-error="$CACHE/init.log"
  fi
  log "启动 mysqld（socket=$SOCKET port=$PORT，仅监听本机）"
  nohup mysqld --datadir="$DATADIR" --socket="$SOCKET" --port="$PORT" --mysqlx=OFF \
    --pid-file="$PIDFILE" --log-error="$LOGFILE" --tmpdir="$CACHE/tmp" >/dev/null 2>&1 &
  for _ in $(seq 1 60); do
    if is_up; then
      log "就绪：$(mysql_cli -Nse 'SELECT VERSION()')"
      return 0
    fi
    sleep 1
  done
  log "60 秒内没起来，看日志：$LOGFILE"
  return 1
}

down() {
  if [ -f "$PIDFILE" ]; then
    mysql_cli -e "SHUTDOWN" >/dev/null 2>&1 || kill "$(cat "$PIDFILE")" 2>/dev/null || true
    log "已停止本脚本起的 mysqld"
  else
    log "没有本脚本起的实例（PID 文件不存在）"
  fi
}

demo() {
  up
  cd "$HERE"

  run() {
    log "sql/$1"
    mysql_cli < "sql/$1"
  }

  log "=== 第 1 步：建表（贴源变更日志 / 维度 / 事实 / 贴源事实）==="
  run 00_schema.sql
  run 10_stg_load.sql
  run 15_stg_sales.sql

  log "=== 第 2 步：从变更日志重建 SCD-2 版本链 ==="
  run 20_dim_rebuild.sql

  log "=== 第 3 步：事实装载（写入时锁定代理键，as-of join）==="
  run 30_fact_load.sql

  log "=== 第 4 步：两种口径查询 + 总额对账 ==="
  run 40_queries.sql

  log "=== 第 5 步：维度链健康检查（应无输出 / 0）==="
  run 50_audit.sql

  log "=== 第 6 步：迟到 4 个月的变更到达 ==="
  run 35_key_snapshot.sql
  run 60_late_arrival.sql
  run 20_dim_rebuild.sql
  log "--- 迟到变更后：事实有几行口径对不上 ---"
  run 50_audit.sql

  log "=== 第 7 步：回溯修正 + 验收（键稳定 / 幂等）==="
  run 70_backfill.sql
  run 75_verify.sql

  log "=== 第 8 步：反例——用 SCD-1 覆盖类目，历史报表被改写 ==="
  run 80_bad_scd1.sql

  log "=== 第 9 步：全流程重跑（幂等性）==="
  run 10_stg_load.sql >/dev/null
  run 20_dim_rebuild.sql >/dev/null
  run 30_fact_load.sql >/dev/null
  mysql_cli dw -e "SELECT (SELECT COUNT(*) FROM dim_product) AS dim_rows, (SELECT COUNT(*) FROM fact_sales) AS fact_rows, (SELECT SUM(amount) FROM fact_sales) AS total;"

  log "=== 第 10 步：分析引擎侧（DuckDB 2.0.1）的 MERGE INTO ==="
  if [ -d "$PYLIBS/duckdb" ]; then
    (cd "$HERE/duckdb" && PYTHONPATH="$PYLIBS" python3 scd2_merge.py)
  else
    log "跳过：未找到 $PYLIBS/duckdb（pip3 install --target $PYLIBS duckdb）"
  fi

  log "全部步骤完成。原始输出：$CACHE/verify.log"
}

case "${1:-all}" in
  up) up ;;
  demo) demo ;;
  down) down ;;
  all) demo ;;
  *) echo "用法：$0 {up|demo|down|all}"; exit 1 ;;
esac
