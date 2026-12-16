#!/usr/bin/env bash
# 接 run.sh 中断处继续（快照导入已完成），只操作 luban718b 自建容器。
set -uo pipefail
ROOT=/root/luban718b-verify-20261216
C0=luban718b-mysql-0
C1=luban718b-mysql-1
say() { echo; echo "### $*"; }
OUT=$ROOT/raw/production-remote.txt
log() { echo "$@" | tee -a "$OUT"; }
logcmd() { log "\$ $*"; "$@" 2>&1 | tee -a "$OUT"; }

say "失败路径 1：从库 super_read_only=ON 时直接写" | tee -a "$OUT"
logcmd docker exec "$C1" mysql -uroot -e "INSERT INTO test.messages (message) VALUES ('should_not_write');"

say "把 dump 注释里的位点拼成 CHANGE MASTER TO" | tee -a "$OUT"
LINE=$(grep -m1 '^-- CHANGE MASTER TO ' "$ROOT/raw/master-dump.sql" | sed 's/^-- //')
STMT=$(printf '%s' "$LINE" | sed "s/CHANGE MASTER TO /CHANGE MASTER TO MASTER_HOST='mysql-0.mysql', MASTER_USER='repl', MASTER_PASSWORD='replpass', MASTER_CONNECT_RETRY=10, /")
log "$STMT"
printf '%s\nSTART REPLICA;\n' "$STMT" | docker exec -i "$C1" mysql -uroot 2>&1 | tee -a "$OUT"
docker exec "$C1" mysql -uroot -e 'SET GLOBAL super_read_only=ON;' 2>&1 | tee -a "$OUT"
docker exec "$C1" sh -c 'touch /var/lib/mysql/.replicated' 2>&1 | tee -a "$OUT"
sleep 3

say "复制状态" | tee -a "$OUT"
logcmd docker exec "$C1" mysql -uroot -e 'SHOW REPLICA STATUS\G'
logcmd docker exec "$C1" mysql -N -B -uroot -e 'SELECT @@server_id, @@super_read_only;'

say "主库写、从库读" | tee -a "$OUT"
logcmd docker exec "$C0" mysql -uroot -e "INSERT INTO test.messages (message) VALUES ('verified');"
sleep 2
log "mysql-0:"
logcmd docker exec "$C0" mysql -N -B -uroot -e 'SELECT id, message FROM test.messages;'
log "mysql-1:"
logcmd docker exec "$C1" mysql -N -B -uroot -e 'SELECT id, message FROM test.messages;'

say "幂等标记" | tee -a "$OUT"
logcmd docker exec "$C1" sh -c 'if [ -f /var/lib/mysql/.replicated ]; then echo "SKIP: .replicated exists -> init skipped"; else echo "RUN: init"; fi'

say "失败路径 2：错误 binlog 文件名" | tee -a "$OUT"
logcmd docker exec "$C1" mysql -uroot -e "STOP REPLICA; CHANGE MASTER TO MASTER_LOG_FILE='mysql-bin.999999', MASTER_LOG_POS=4; START REPLICA;"
sleep 8
logcmd docker exec "$C1" mysql -uroot -e 'SHOW REPLICA STATUS\G'

say "可退：改回 dump 位点" | tee -a "$OUT"
GOOD_FILE=$(printf '%s' "$LINE" | sed -n "s/.*MASTER_LOG_FILE='\([^']*\)'.*/\1/p")
GOOD_POS=$(printf '%s' "$LINE" | sed -n 's/.*MASTER_LOG_POS=\([0-9]*\).*/\1/p')
log "restore to $GOOD_FILE:$GOOD_POS"
logcmd docker exec "$C1" mysql -uroot -e "STOP REPLICA; CHANGE MASTER TO MASTER_LOG_FILE='$GOOD_FILE', MASTER_LOG_POS=$GOOD_POS; START REPLICA;"
sleep 5
logcmd docker exec "$C1" mysql -uroot -e 'SHOW REPLICA STATUS\G'
log "PRODUCTION_DONE"
