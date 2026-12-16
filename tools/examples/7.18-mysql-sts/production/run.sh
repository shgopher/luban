#!/usr/bin/env bash
# 7.18 生产版：远程 Ubuntu + Docker 真跑 MySQL 8.0.46 主从。
# 只创建 luban718-* 自建对象；不删除远程既有容器 / 镜像 / 目录 / 数据。
# 重复运行前需要人工确认并清理自建对象（README 给出命令，脚本不自动删）。
set -uo pipefail

PREFIX=${PREFIX:-luban718}
ROOT=/root/${PREFIX}-verify-20261216
NET=${PREFIX}-net
C0=${PREFIX}-mysql-0
C1=${PREFIX}-mysql-1
V0=${PREFIX}-data-0
V1=${PREFIX}-data-1
F0=${PREFIX}-conf-0
F1=${PREFIX}-conf-1

say() { echo; echo "### $*"; }
fail() { echo "FATAL: $*" >&2; exit 1; }
wait_mysql() {
  local c=$1 i=0
  until docker exec "$c" mysqladmin ping -h127.0.0.1 -uroot >/dev/null 2>&1; do
    i=$((i + 1)); [ "$i" -gt 180 ] && fail "$c 180s 内没有就绪"
    sleep 1
  done
}

say "环境"
cat /etc/os-release | head -3
uname -r
docker version --format 'server={{.Server.Version}}'
docker exec d78-control-plane kubectl version --output=yaml | grep -m1 'gitVersion:'
docker run --rm mysql:8.0 mysqld --version 2>&1 | tail -1

say "前置检查：只建自建对象"
for c in "$C0" "$C1"; do
  docker ps -a --format '{{.Names}}' | grep -qx "$c" && fail "$c 已存在，先按 README 清理"
done
for v in "$V0" "$V1" "$F0" "$F1"; do
  docker volume ls --format '{{.Name}}' | grep -qx "$v" && fail "$v 已存在，先按 README 清理"
done
docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET"
for v in "$V0" "$V1" "$F0" "$F1"; do docker volume create "$v" >/dev/null; done

mkdir -p "$ROOT/conf" "$ROOT/raw"
cat > "$ROOT/conf/master.cnf" <<'EOF'
[mysqld]
log-bin=mysql-bin
binlog-format=ROW
EOF
cat > "$ROOT/conf/slave.cnf" <<'EOF'
[mysqld]
log-bin=mysql-bin
binlog-format=ROW
EOF

say "Init Container 语义：hostname 序号 -> server-id + 角色配置"
for pair in "mysql-0:$F0" "mysql-1:$F1"; do
  h=${pair%%:*}; v=${pair##*:}
  docker run --rm --name "luban718-init-$h" --hostname "$h" \
    -v "$ROOT/conf:/mnt/config-map:ro" -v "$v:/mnt/conf.d" mysql:8.0 \
    bash -c '
      set -e
      [[ "$HOSTNAME" =~ -([0-9]+)$ ]] || exit 1
      ordinal=${BASH_REMATCH[1]}
      echo "[mysqld]" > /mnt/conf.d/server-id.cnf
      echo "server-id=$((100 + ordinal))" >> /mnt/conf.d/server-id.cnf
      if [[ $ordinal -eq 0 ]]; then cp /mnt/config-map/master.cnf /mnt/conf.d/; else cp /mnt/config-map/slave.cnf /mnt/conf.d/; fi
      echo "HOSTNAME=$HOSTNAME ORDINAL=$ordinal"
      echo "--- /mnt/conf.d/server-id.cnf"; cat /mnt/conf.d/server-id.cnf
      echo "--- /mnt/conf.d/master.cnf or slave.cnf"; tail -n +2 /mnt/conf.d/*.cnf | grep -v '^\[mysqld\]'
    '
done

say "启动主库（固定 DNS 别名 mysql-0.mysql，独立数据卷 V0）"
docker run -d --name "$C0" --hostname mysql-0 --network "$NET" --network-alias mysql-0.mysql \
  -e MYSQL_ALLOW_EMPTY_PASSWORD=1 -e MYSQL_ROOT_HOST='%' \
  -v "$V0:/var/lib/mysql" -v "$F0:/etc/mysql/conf.d:ro" \
  mysql:8.0 --innodb-buffer-pool-size=32M --performance-schema=OFF --mysqlx=0 --skip-name-resolve >/dev/null
wait_mysql "$C0"
docker exec "$C0" mysql -N -B -uroot -e "SELECT VERSION(), @@server_id, @@log_bin, @@super_read_only;"
docker exec "$C0" sh -c 'getent hosts mysql-0.mysql || true'
docker volume inspect "$V0" --format '{{.Name}} -> {{.Mountpoint}}'

say "主库造数据 + 复制账号"
docker exec "$C0" mysql -uroot -e "
  CREATE DATABASE IF NOT EXISTS test;
  CREATE TABLE IF NOT EXISTS test.messages (id INT AUTO_INCREMENT PRIMARY KEY, message VARCHAR(250));
  INSERT INTO test.messages (message) VALUES ('hello');
  CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED WITH mysql_native_password BY 'replpass';
  GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%';
  FLUSH PRIVILEGES;"
docker exec "$C0" mysql -N -B -uroot -e 'SELECT * FROM test.messages;'

say "取一致性快照（mysqldump 注释里带主库 binlog 位点）"
docker exec "$C0" mysqldump -uroot --single-transaction --source-data=2 --set-gtid-purged=OFF --databases test \
  > "$ROOT/raw/master-dump.sql"
grep -m1 '^-- CHANGE MASTER TO ' "$ROOT/raw/master-dump.sql"

say "启动从库（V1 独立盘、slave.cnf 只读、固定 DNS 别名）"
docker run -d --name "$C1" --hostname mysql-1 --network "$NET" --network-alias mysql-1.mysql \
  -e MYSQL_ALLOW_EMPTY_PASSWORD=1 -e MYSQL_ROOT_HOST='%' \
  -v "$V1:/var/lib/mysql" -v "$F1:/etc/mysql/conf.d:ro" \
  mysql:8.0 --innodb-buffer-pool-size=32M --performance-schema=OFF --mysqlx=0 --skip-name-resolve >/dev/null
wait_mysql "$C1"
docker exec "$C1" mysql -N -B -uroot -e "SELECT VERSION(), @@server_id, @@super_read_only;"

say "导入快照（先关 super_read_only，导入后还原）"
docker exec "$C1" mysql -uroot -e 'SET GLOBAL super_read_only=OFF;'
docker exec -i "$C1" mysql -uroot < "$ROOT/raw/master-dump.sql"
docker exec "$C1" mysql -uroot -e 'SET GLOBAL super_read_only=ON;'

say "失败路径 1：super_read_only 挡住直接写从库"
docker exec "$C1" mysql -uroot -e "CREATE DATABASE should_fail;" 2>&1 || true

say "把 dump 注释里的位点拼成 CHANGE MASTER TO"
LINE=$(grep -m1 '^-- CHANGE MASTER TO ' "$ROOT/raw/master-dump.sql" | sed 's/^-- //')
STMT=$(printf '%s' "$LINE" | sed "s/CHANGE MASTER TO /CHANGE MASTER TO MASTER_HOST='mysql-0.mysql', MASTER_USER='repl', MASTER_PASSWORD='replpass', MASTER_CONNECT_RETRY=10, /")
echo "$STMT"
{ echo "$STMT"; echo 'START REPLICA;'; } | docker exec -i "$C1" mysql -uroot
docker exec "$C1" mysql -uroot -e 'SET GLOBAL super_read_only=ON;'
docker exec "$C1" sh -c 'touch /var/lib/mysql/.replicated'
sleep 3

say "复制状态与真实读写"
docker exec "$C1" mysql -uroot -e 'SHOW REPLICA STATUS\G' | grep -E 'Source_Host|Replica_IO_Running|Replica_SQL_Running|Last_IO_Error'
docker exec "$C0" mysql -uroot -e "INSERT INTO test.messages (message) VALUES ('verified');"
sleep 2
echo "mysql-0:"; docker exec "$C0" mysql -N -B -uroot -e 'SELECT id, message FROM test.messages;'
echo "mysql-1:"; docker exec "$C1" mysql -N -B -uroot -e 'SELECT id, message FROM test.messages;'

say "幂等标记：Init 阶段看到 marker 会跳过"
docker exec "$C1" sh -c 'if [ -f /var/lib/mysql/.replicated ]; then echo "SKIP: .replicated exists -> init skipped"; else echo "RUN: init"; fi'

say "失败路径 2：错误的 binlog 文件名让 I/O 线程停住"
docker exec "$C1" mysql -uroot -e "STOP REPLICA; CHANGE MASTER TO MASTER_LOG_FILE='mysql-bin.999999', MASTER_LOG_POS=4; START REPLICA;"
sleep 3
docker exec "$C1" mysql -uroot -e 'SHOW REPLICA STATUS\G' | grep -E 'Replica_IO_Running|Last_IO_Error'

say "可退：改成主库当前位点，复制恢复"
read -r GOOD_FILE GOOD_POS _ < <(docker exec "$C0" mysql -N -B -uroot -e 'SHOW MASTER STATUS')
echo "restore to $GOOD_FILE:$GOOD_POS (SHOW MASTER STATUS on mysql-0)"
docker exec "$C1" mysql -uroot -e "STOP REPLICA; CHANGE MASTER TO MASTER_LOG_FILE='$GOOD_FILE', MASTER_LOG_POS=$GOOD_POS; START REPLICA;"
sleep 5
docker exec "$C1" mysql -uroot -e 'SHOW REPLICA STATUS\G' | grep -E 'Replica_IO_Running|Replica_SQL_Running|Last_IO_Error|Seconds_Behind_Source'

say "清理边界：本脚本不删除任何远程既有或自建对象；清理命令见 README"
docker ps --format '{{.Names}}\t{{.Status}}' | grep '^luban718' | sort
echo "PRODUCTION_DONE"
