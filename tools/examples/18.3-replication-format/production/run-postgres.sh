#!/bin/bash
# 18.3 生产版 B：PostgreSQL 16.4 逻辑解码，看真正的「逻辑变更事件」与复制标识失败。
# 用法：bash run-postgres.sh <容器名>
# 前置：镜像 postgres:16.4，启动时带 -c wal_level=logical；只在本机容器里建表/建槽/删自建槽。
set -u
CN="${1:-luban183-pg}"
q() { docker exec -i "$CN" psql -U postgres -X -v ON_ERROR_STOP=1 -c "$1" 2>&1; }
step() { printf '\n===== %s =====\n' "$1"; }
cmd() { printf '$ %s\n' "$1"; }

step '0 版本与逻辑解码开关'
cmd 'SELECT version(); SHOW wal_level;'
q "SELECT version(); SHOW wal_level;"

step '1 有主键 + REPLICA IDENTITY FULL：事件带完整前后镜像'
cmd 'CREATE TABLE orders(id int PRIMARY KEY, status text, score int); ALTER TABLE orders REPLICA IDENTITY FULL;'
q 'DROP TABLE IF EXISTS orders; CREATE TABLE orders(id int PRIMARY KEY, status text, score int); ALTER TABLE orders REPLICA IDENTITY FULL;'
cmd "SELECT pg_create_logical_replication_slot('luban183_slot','test_decoding'); INSERT INTO orders VALUES(42,'open',81); UPDATE orders SET status='closed', score=81 WHERE id=42;"
q "SELECT pg_create_logical_replication_slot('luban183_slot','test_decoding'); INSERT INTO orders VALUES(42,'open',81); UPDATE orders SET status='closed', score=81 WHERE id=42;"
cmd "SELECT lsn, xid, data FROM pg_logical_slot_peek_changes('luban183_slot', NULL, NULL);"
q "SELECT lsn, xid, data FROM pg_logical_slot_peek_changes('luban183_slot', NULL, NULL);"

step '2 缺复制标识：UPDATE 事件没有 old-key，下游拿不到旧值'
cmd 'CREATE TABLE orders_noid(id int, status text); INSERT INTO orders_noid VALUES(42, $$open$$); UPDATE orders_noid SET status=$$closed$$ WHERE id=42;'
q "DROP TABLE IF EXISTS orders_noid; CREATE TABLE orders_noid(id int, status text); INSERT INTO orders_noid VALUES(42,'open'); UPDATE orders_noid SET status='closed' WHERE id=42;"
cmd "SELECT data FROM pg_logical_slot_peek_changes('luban183_slot', NULL, NULL);"
q "SELECT data FROM pg_logical_slot_peek_changes('luban183_slot', NULL, NULL);"

step '3 可退：删掉自建槽，返回干净状态'
cmd "SELECT pg_drop_replication_slot('luban183_slot'); SELECT slot_name FROM pg_replication_slots;"
q "SELECT pg_drop_replication_slot('luban183_slot'); SELECT slot_name FROM pg_replication_slots;"
