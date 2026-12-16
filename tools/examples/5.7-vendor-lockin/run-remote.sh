#!/bin/bash
# 远程 Ubuntu 24.04 / Docker 29.10.2 迁移沙盘：两个网络模拟两家云，真导真恢复。
# 只创建 luban57-* 自建容器与网络，不碰任何既有对象。
set -u
D=/root/luban57-20261216
R=$D/raw
mkdir -p "$R"

# 1. 两张隔离网络 = 两家云的 VPC
docker network inspect luban57-a >/dev/null 2>&1 || docker network create luban57-a
docker network inspect luban57-b >/dev/null 2>&1 || docker network create luban57-b

# 2. 云 A：真实 PostgreSQL
docker run -d --name luban57-a-db --network luban57-a \
  -e POSTGRES_PASSWORD=pgpass -p 15432:5432 postgres:16-alpine >/dev/null
for i in $(seq 1 60); do
  docker exec luban57-a-db pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done
docker exec luban57-a-db pg_isready -U postgres > "$R/01-a-ready.txt" 2>&1

# 3. 云 A 初始化：表、1000 行、视图、专用角色（模拟身份锁定）
docker exec -i luban57-a-db psql -U postgres > "$R/02-a-init.txt" 2>&1 <<'SQL'
CREATE ROLE app_reader LOGIN PASSWORD 'reader123';
CREATE TABLE orders (id bigserial PRIMARY KEY, sku text NOT NULL, amount numeric(12,2) NOT NULL);
INSERT INTO orders (sku, amount) SELECT 'SKU-' || g, (g % 100) + 0.5 FROM generate_series(1,1000) g;
CREATE VIEW order_summary AS SELECT sku, sum(amount) AS total FROM orders GROUP BY sku;
GRANT SELECT ON orders TO app_reader;
SQL

# 4. A 的行数 / 金额 / 校验和
docker exec luban57-a-db psql -U postgres -t -A \
  -c "SELECT count(*) || '/' || sum(amount) || '/' || md5(string_agg(sku, ',' ORDER BY id)) FROM orders;" \
  > "$R/03-a-checksum.txt" 2>&1

# 5. 两种导出：只导数据 vs 全量自定义格式
docker exec luban57-a-db pg_dump -U postgres --data-only -t orders > "$D/data-only.sql" 2> "$R/04-dump-err.txt"
echo "data-only.sql bytes=$(wc -c < "$D/data-only.sql")" > "$R/04-dump-size.txt"
docker exec luban57-a-db pg_dump -U postgres -Fc -f /tmp/full.dump > "$R/04-dump-full.txt" 2>&1
docker cp luban57-a-db:/tmp/full.dump "$D/full.dump" >/dev/null

# 6. 云 B：空库
docker run -d --name luban57-b-db --network luban57-b \
  -e POSTGRES_PASSWORD=pgpass -p 15433:5432 postgres:16-alpine >/dev/null
for i in $(seq 1 60); do
  docker exec luban57-b-db pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done

# 7. 失败路径一：只有数据文件，没有建表语句
docker exec -i luban57-b-db psql -U postgres < "$D/data-only.sql" > "$R/05-fail-dataonly.txt" 2>&1
echo "exit=$?" >> "$R/05-fail-dataonly.txt"

# 8. 失败路径二：全量 dump 也不带角色，GRANT 引用了不存在的 app_reader
docker cp "$D/full.dump" luban57-b-db:/tmp/full.dump >/dev/null
docker exec luban57-b-db pg_restore -U postgres -d postgres --no-owner /tmp/full.dump > "$R/06-fail-role.txt" 2>&1
echo "exit=$?" >> "$R/06-fail-role.txt"

# 9. 修复：先建角色，再幂等恢复
docker exec luban57-b-db psql -U postgres -c "CREATE ROLE app_reader LOGIN PASSWORD 'reader123';" > "$R/07-create-role.txt" 2>&1
docker exec luban57-b-db pg_restore -U postgres -d postgres --clean --if-exists /tmp/full.dump > "$R/08-restore-ok.txt" 2>&1
echo "exit=$?" >> "$R/08-restore-ok.txt"

# 10. B 的校验和必须与 A 逐字一致
docker exec luban57-b-db psql -U postgres -t -A \
  -c "SELECT count(*) || '/' || sum(amount) || '/' || md5(string_agg(sku, ',' ORDER BY id)) FROM orders;" \
  > "$R/09-b-checksum.txt" 2>&1

# 11. 网络层：两张 VPC 未打通时连不上，打通后能连
AIP=$(docker inspect -f '{{.NetworkSettings.Networks.luban57-a.IPAddress}}' luban57-a-db)
echo "AIP=$AIP" > "$R/10-net-before.txt"
timeout 15 docker exec -e PGPASSWORD=pgpass luban57-b-db psql -h "$AIP" -U postgres -t -A -c 'select 1' >> "$R/10-net-before.txt" 2>&1
echo "exit=$?" >> "$R/10-net-before.txt"
docker network connect luban57-a luban57-b-db > "$R/11-net-connect.txt" 2>&1
timeout 15 docker exec -e PGPASSWORD=pgpass luban57-b-db psql -h "$AIP" -U postgres -t -A -c 'select 1' > "$R/12-net-after.txt" 2>&1
echo "exit=$?" >> "$R/12-net-after.txt"

# 12. 双跑期：两套实例同时在跑
docker stats --no-stream --format '{{.Name}} mem={{.MemUsage}} cpu={{.CPUPerc}}' \
  luban57-a-db luban57-b-db > "$R/13-dualrun.txt" 2>&1

echo SCRIPT_DONE
