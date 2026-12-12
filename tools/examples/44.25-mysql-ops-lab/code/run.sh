#!/usr/bin/env bash
# 44.25 配套实验：只创建/读取，不删除任何容器、数据库或文件。
# 依赖：docker。默认容器名 luban4425-mysql，已存在时直接复用。
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
NAME=${NAME:-luban4425-mysql}
PW=${PW:-Lab4425Seed}

if ! docker ps -a --format '{{.Names}}' | grep -q "^$NAME$"; then
  docker run -d --name "$NAME" -e MYSQL_ROOT_PASSWORD="$PW" mysql:8.0.46 \
    --server-id=44251 --log-bin=mysql-bin --binlog-format=ROW --binlog-row-image=FULL \
    --gtid-mode=ON --enforce-gtid-consistency=ON \
    --innodb-buffer-pool-size=32M --max-connections=50 >/dev/null
fi

# 有些共享主机会改写 MYSQL_ROOT_PASSWORD，按容器实际环境值取密码
PW=$(docker inspect "$NAME" --format '{{range .Config.Env}}{{println .}}{{end}}' \
  | grep '^MYSQL_ROOT_PASSWORD=' | cut -d= -f2)

for _ in $(seq 1 150); do
  docker exec "$NAME" mysql -uroot -p"$PW" -e 'SELECT 1' >/dev/null 2>&1 && break
  sleep 2
done
if ! docker exec "$NAME" mysql -uroot -p"$PW" -e 'SELECT 1' >/dev/null 2>&1; then
  echo "MySQL 未就绪，容器日志尾部：" >&2
  docker logs "$NAME" 2>&1 | tail -20 >&2
  exit 1
fi

echo "== 环境"
docker exec "$NAME" mysql -uroot -p"$PW" -t -e "SELECT VERSION() AS version, @@binlog_format AS fmt, @@binlog_row_image AS img, @@innodb_autoinc_lock_mode AS lock_mode;"

echo
echo "== 1. 误删与闪回（故意留下删除后的状态供核对）"
docker exec -i "$NAME" mysql --force -uroot -p"$PW" < "$HERE/01-delete-flashback.sql" || true

echo
echo "== 2. 自增空洞（故意报 1062/1238）"
docker exec -i "$NAME" mysql --force -uroot -p"$PW" < "$HERE/02-autoinc.sql" || true

echo
echo "== 3. ID 到顶（故意报 1062/1467）"
docker exec -i "$NAME" mysql --force -uroot -p"$PW" < "$HERE/03-id-limit.sql" || true

echo
echo "== 4. 分区裁剪与 DROP PARTITION"
docker exec -i "$NAME" mysql --force -uroot -p"$PW" < "$HERE/04-partition.sql" || true

echo
echo "== 完成：容器与数据保留，不做任何删除"
