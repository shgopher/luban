#!/usr/bin/env bash
# 7.18 最终连贯证据：文件落盘再导入，避免进程替换吞输出。
set -uo pipefail
ROOT=/root/luban718b-verify-20261216
C0=luban718b-mysql-0
C1=luban718b-mysql-1
OUT=$ROOT/raw/production-final.txt
DUMP=$ROOT/raw/master-dump-final.sql
: > "$OUT"
say() { echo | tee -a "$OUT"; echo "### $*" | tee -a "$OUT"; }
run() { echo "\$ $*" | tee -a "$OUT"; "$@" 2>&1 | tee -a "$OUT"; }
sql() { echo "\$ docker exec $1 mysql -uroot -e \"$2\"" | tee -a "$OUT"; docker exec "$1" mysql -uroot -e "$2" 2>&1 | tee -a "$OUT"; }

say "环境：远程 Ubuntu + Docker 上的 MySQL 8.0.46"
run cat /etc/os-release
run docker version --format 'server={{.Server.Version}}'
run docker exec "$C0" mysql -N -B -uroot -e "SELECT VERSION(), @@server_id, @@log_bin;"
run docker exec "$C1" mysql -N -B -uroot -e "SELECT VERSION(), @@server_id;"
run docker exec "$C1" sh -c 'getent hosts mysql-0.mysql'
run docker volume inspect luban718b-data-0 --format '{{.Name}} -> {{.Mountpoint}}'
run docker volume inspect luban718b-data-1 --format '{{.Name}} -> {{.Mountpoint}}'

say "重取一致性快照（文件落盘）"
run docker exec "$C0" mysqldump -uroot --single-transaction --source-data=2 --set-gtid-purged=OFF --databases test
docker exec "$C0" mysqldump -uroot --single-transaction --source-data=2 --set-gtid-purged=OFF --databases test > "$DUMP"
LINE=$(grep -m1 '^-- CHANGE MASTER TO ' "$DUMP" | sed 's/^-- //')
echo "DUMP_FILE=$DUMP" | tee -a "$OUT"
echo "DUMP_POS_LINE=$LINE" | tee -a "$OUT"
run docker exec "$C0" mysql -N -B -uroot -e "SHOW MASTER STATUS"

say "从库重建：停复制、关只读、清库、导入 dump、开只读"
sql "$C1" "STOP REPLICA; RESET REPLICA ALL; SET GLOBAL super_read_only=OFF; DROP DATABASE IF EXISTS test;"
echo "\$ docker exec -i $C1 mysql -uroot < $DUMP" | tee -a "$OUT"
docker exec -i "$C1" mysql -uroot < "$DUMP" 2>&1 | tee -a "$OUT"
run docker exec "$C1" mysql -N -B -uroot -e "SELECT id,message FROM test.messages;"
sql "$C1" "SET GLOBAL super_read_only=ON;"

say "拼 CHANGE MASTER TO 并启动复制"
STMT=$(printf '%s' "$LINE" | sed "s/CHANGE MASTER TO /CHANGE MASTER TO MASTER_HOST='mysql-0.mysql', MASTER_USER='repl', MASTER_PASSWORD='replpass', MASTER_CONNECT_RETRY=10, /")
echo "$STMT" | tee -a "$OUT"
sql "$C1" "$STMT"
sql "$C1" "START REPLICA;"
sleep 4

say "复制状态与真实读写"
sql "$C1" "SHOW REPLICA STATUS\G"
sql "$C0" "INSERT INTO test.messages (message) VALUES ('from-primary');"
sleep 2
run docker exec "$C0" mysql -N -B -uroot -e "SELECT id,message FROM test.messages;"
run docker exec "$C1" mysql -N -B -uroot -e "SELECT id,message FROM test.messages;"

say "失败路径 1：从库 super_read_only 挡住写入"
sql "$C1" "INSERT INTO test.messages (message) VALUES ('should-not-exist');"

say "失败路径 2：错误 binlog 文件名让 I/O 线程停住"
sql "$C1" "STOP REPLICA; CHANGE MASTER TO MASTER_LOG_FILE='mysql-bin.999999', MASTER_LOG_POS=4; START REPLICA;"
sleep 6
sql "$C1" "SHOW REPLICA STATUS\G"

say "可退：改回主库当前位点，写新行验证恢复"
read -r GOOD_FILE GOOD_POS _ < <(docker exec "$C0" mysql -N -B -uroot -e 'SHOW MASTER STATUS')
echo "SHOW MASTER STATUS on mysql-0: $GOOD_FILE $GOOD_POS" | tee -a "$OUT"
sql "$C1" "STOP REPLICA; CHANGE MASTER TO MASTER_LOG_FILE='$GOOD_FILE', MASTER_LOG_POS=$GOOD_POS; START REPLICA;"
sql "$C0" "INSERT INTO test.messages (message) VALUES ('after-recovery');"
sleep 4
sql "$C1" "SHOW REPLICA STATUS\G"
run docker exec "$C1" mysql -N -B -uroot -e "SELECT id,message FROM test.messages;"

say "幂等标记与清理边界"
run docker exec "$C1" sh -c 'if [ -f /var/lib/mysql/.replicated ]; then echo "SKIP: .replicated exists -> init skipped"; else echo "RUN: init"; fi'
echo "不删除任何远程既有或自建对象；清理命令见 README。" | tee -a "$OUT"
echo "FINAL_DONE" | tee -a "$OUT"
