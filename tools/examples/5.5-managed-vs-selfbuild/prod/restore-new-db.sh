#!/bin/bash
# 5.5 生产版补充：备份文件结构 + 恢复到新库（对应开场「恢复实例地址变了」的坑）。
# 只操作本脚本自建的容器 / 库 / 临时文件，跑完删容器。
set -u
NAME=l55x
WORK="${WORK:-/tmp/luban55-pg}"
mkdir -p "$WORK"

echo "=== AUTH RULES：为什么 127.0.0.1 不验口令、桥接 IP 才验 ==="
docker exec "$NAME" sh -c "grep -vE '^#|^$' /var/lib/postgresql/data/pg_hba.conf"

echo "=== MAGIC BYTES：合法备份文件开头是 PGDMP，损坏文件没有 ==="
file "$WORK/backup2.dump"
xxd -l 16 "$WORK/backup2.dump"

echo "=== RESTORE LIST：备份里有哪些对象 ==="
docker cp "$WORK/backup2.dump" "$NAME:/tmp/b.dump" >/dev/null
docker exec "$NAME" pg_restore -l /tmp/b.dump | grep -E "TABLE DATA|orders"

echo "=== 恢复到 NEW DATABASE：托管恢复常新建实例，库名/地址会变 ==="
docker exec "$NAME" psql -U postgres -c "CREATE DATABASE orders_restore;" >/dev/null
docker exec "$NAME" pg_restore -U postgres -d orders_restore -Fc /tmp/b.dump 2>&1 | grep -v "^$" | head -5
echo "-- new db rows --"
docker exec "$NAME" psql -U postgres -d orders_restore -c "SELECT * FROM orders;"
echo "-- 原库误删后：0 张 orders 表；新库：1 张（数据在新库，应用要改连接串） --"
docker exec "$NAME" psql -U postgres -c "DROP TABLE orders;" >/dev/null
docker exec "$NAME" psql -U postgres -tAc "SELECT count(*) FROM pg_tables WHERE tablename='orders';"
docker exec "$NAME" psql -U postgres -d orders_restore -tAc "SELECT count(*) FROM pg_tables WHERE tablename='orders';"

echo "=== ROLLBACK：只删本脚本自建的容器 ==="
docker rm -f "$NAME" >/dev/null && echo "container $NAME removed"
