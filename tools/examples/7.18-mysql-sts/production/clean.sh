#!/usr/bin/env bash
# 7.18 生产版连贯证据：在已启动的 luban718b 两容器上按顺序跑一遍完整闭环。
# 所有回显真实，日志写到 raw/production-clean.txt。
set -uo pipefail
ROOT=/root/luban718b-verify-20261216
C0=luban718b-mysql-0
C1=luban718b-mysql-1
OUT=$ROOT/raw/production-clean.txt
: > "$OUT"
say() { echo | tee -a "$OUT"; echo "### $*" | tee -a "$OUT"; }
run() { echo "\$ $*" | tee -a "$OUT"; "$@" 2>&1 | tee -a "$OUT"; }
sql() { echo "\$ docker exec $1 mysql ... $2" | tee -a "$OUT"; docker exec "$1" mysql -uroot -e "$2" 2>&1 | tee -a "$OUT"; }

say "环境与固定版本"
run cat /etc/os-release
run docker version
run docker exec "$C0" mysql -N -B -uroot -e "SELECT VERSION(), @@server_id, @@log_bin;"
run docker exec "$C1" mysql -N -B -uroot -e "SELECT VERSION(), @@server_id, @@super_read_only;"
run docker exec "$C1" sh -c 'getent hosts mysql-0.mysql'
run docker volume inspect luban718b-data-0
run docker volume inspect luban718b-data-1

say "重取一致性快照，主库当前位点"
run docker exec "$C0" mysqldump -uroot --single-transaction --source-data=2 --set-gtid-purged=OFF --databases test
run docker exec "$C0" mysql -N -B -uroot -e "SHOW MASTER STATUS"
LINE=$(docker exec "$C0" mysqldump -uroot --single-transaction --source-data=2 --set-gtid-purged=OFF --databases test | grep -m1 '^-- CHANGE MASTER TO ' | sed 's/^-- //')

say "从库重放初始化：先停复制、清状态、关只读、重建表"
sql "$C1" "STOP REPLICA; RESET REPLICA ALL; SET GLOBAL super_read_only=OFF; DROP DATABASE IF EXISTS test;"
docker exec "$C1" mysql -uroot < <(docker exec "$C0" mysqldump -uroot --single-transaction --source-data=2 --set-gtid-purged=OFF --databases test)
echo "\$ docker exec -i $C1 mysql -uroot < master-dump.sql (rc=$?)" | tee -a "$OUT"

say "把 dump 注释里的位点拼成 CHANGE MASTER TO 并启动复制"
STMT=$(printf '%s' "$LINE" | sed "s/CHANGE MASTER TO /CHANGE MASTER TO MASTER_HOST='mysql-0.mysql', MASTER_USER='repl', MASTER_PASSWORD='replpass', MASTER_CONNECT_RETRY=10, /")
echo "$STMT" | tee -a "$OUT"
sql "$C1" "$STMT"
sql "$C1" "START REPLICA; SET GLOBAL super_read_only=ON;"
sleep 3

say "复制状态与读写分离"
sql "$C1" "SHOW REPLICA STATUS\G"
sql "$C0" "INSERT INTO test.messages (message) VALUES ('from-primary');"
sleep 2
run docker exec "$C0" mysql -N -B -uroot -e "SELECT id,message FROM test.messages;"
run docker exec "$C1" mysql -N -B -uroot -e "SELECT id,message FROM test.messages;"

say "失败路径：从库 super_read_only 挡住写入"
sql "$C1" "INSERT INTO test.messages (message) VALUES ('should-not-exist');"

say "失败路径：错误 binlog 文件名让 I/O 线程停住"
sql "$C1" "STOP REPLICA; CHANGE MASTER TO MASTER_LOG_FILE='mysql-bin.999999', MASTER_LOG_POS=4; START REPLICA;"
sleep 6
sql "$C1" "SHOW REPLICA STATUS\G"

say "可退：改回主库当前位点，写入新行验证恢复"
read -r GOOD_FILE GOOD_POS _ < <(docker exec "$C0" mysql -N -B -uroot -e 'SHOW MASTER STATUS')
echo "SHOW MASTER STATUS on mysql-0: $GOOD_FILE $GOOD_POS" | tee -a "$OUT"
sql "$C1" "STOP REPLICA; CHANGE MASTER TO MASTER_LOG_FILE='$GOOD_FILE', MASTER_LOG_POS=$GOOD_POS; START REPLICA;"
sql "$C0" "INSERT INTO test.messages (message) VALUES ('after-recovery');"
sleep 3
sql "$C1" "SHOW REPLICA STATUS\G"
run docker exec "$C1" mysql -N -B -uroot -e "SELECT id,message FROM test.messages;"

say "幂等标记与清理边界"
run docker exec "$C1" sh -c 'if [ -f /var/lib/mysql/.replicated ]; then echo "SKIP: .replicated exists -> init skipped"; else echo "RUN: init"; fi'
echo "不删除任何远程既有或自建对象；清理命令见 README。" | tee -a "$OUT"
echo "CLEAN_DONE" | tee -a "$OUT"
