#!/usr/bin/env bash
# 在远程 Ubuntu 24.04.1 上跑生产版实验（假设 MySQL 8.0.46 容器 luban4412-mysql 已在 13350 端口）。
# 口令从容器环境变量读取，不写进脚本；按项目约定实验后不删除任何远程对象。
set -uo pipefail
cd "$(dirname "$0")/prod" || exit 1

# 共享机 1 vCPU、别的会话也在编译；用预先 go build 好的二进制，避免 go run 反复编译。
BIN=/root/luban4424-lab/prod/prod
PW=$(docker exec luban4412-mysql printenv MYSQL_ROOT_PASSWORD)
DSN="root:${PW}@tcp(127.0.0.1:13350)/luban4424?parseTime=true&timeout=3s"
export IDGEN_DSN="$DSN"
export GOFLAGS=-mod=mod
export GOPROXY=off

run() { echo; echo "===== $* ====="; "$@"; }

run mysql -uroot -p"$PW" -h127.0.0.1 -P13350 --protocol=TCP -N -e \
  "SELECT VERSION(), @@transaction_isolation, @@innodb_buffer_pool_size; SELECT COUNT(*) FROM luban4424.id_segment;"

# 只重置本实验自己的 biz 计数器（UPDATE，不删除任何对象），保证重跑数字可对照。
mysql -uroot -p"$PW" -h127.0.0.1 -P13350 --protocol=TCP luban4424 -e \
  "UPDATE id_segment SET max_id=0 WHERE biz IN ('order-once','order-restart','order-concurrent','order-bench-step1','order-bench-step1000','order-dup','order-lock');" 2>/dev/null

run "$BIN" -mode=once      -biz=order-once       -step=10
run "$BIN" -mode=restart   -biz=order-restart    -step=10
run "$BIN" -mode=concurrent -biz=order-concurrent -step=1000 -workers=8 -per=1000
run "$BIN" -mode=bench     -biz=order-bench      -n=2000
run "$BIN" -mode=missing   -biz=nosuch           -step=10

echo; echo "===== 失败路径：锁等待 1205 ====="
mysql -uroot -p"$PW" -h127.0.0.1 -P13350 --protocol=TCP luban4424 \
  -e "BEGIN; SELECT * FROM id_segment WHERE biz='order-lock' FOR UPDATE; SELECT SLEEP(4); COMMIT;" &
HOLDER=$!
sleep 1
"$BIN" -mode=lock -biz=order-lock -step=10
wait "$HOLDER" 2>/dev/null

run "$BIN" -mode=duplicate -biz=order-dup -step=10

echo; echo "===== 实验后库内状态（未删除任何对象） ====="
mysql -uroot -p"$PW" -h127.0.0.1 -P13350 --protocol=TCP luban4424 -e \
  "SELECT biz,max_id,step FROM id_segment ORDER BY biz; SELECT COUNT(*) AS inserted_rows FROM t_order_4424;"
