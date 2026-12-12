#!/usr/bin/env bash
# 44.21 生产版失败路径：同一类错误在 MySQL / PostgreSQL 上的真实回显
set -u

echo '### MySQL：ONLY_FULL_GROUP_BY 打开时，SELECT 列不在 GROUP BY 里'
docker exec -i luban4421-mysql mysql -uroot -proot123 luban4421 -e "SELECT status, amount, COUNT(*) FROM orders GROUP BY status LIMIT 3;" 2>&1 || true

echo
echo '### MySQL：Linux 下表名大小写敏感（lower_case_table_names=0）'
docker exec -i luban4421-mysql mysql -uroot -proot123 luban4421 -e "SELECT COUNT(*) FROM Orders;" 2>&1 || true

echo
echo '### MySQL：字符串当数字比较时静默转成 0（不报错，返回 0 行）'
docker exec -i luban4421-mysql mysql -uroot -proot123 luban4421 -e "SELECT COUNT(*) AS n FROM users WHERE id = 'abc';" 2>&1 || true

echo
echo '### PostgreSQL：同样的字符串当 bigint，直接报错 22P02'
docker exec -i luban4421-pg psql -U postgres -d luban4421 -c "SELECT id, name FROM users WHERE id = 'abc' LIMIT 3;" 2>&1 || true

echo
echo '### PostgreSQL：未加引号的混合大小写表名被折叠成小写'
docker exec -i luban4421-pg psql -U postgres -d luban4421 -c 'CREATE TABLE "MixedCase" (id bigint);' 2>&1 || true
docker exec -i luban4421-pg psql -U postgres -d luban4421 -c 'SELECT * FROM MixedCase LIMIT 1;' 2>&1 || true
