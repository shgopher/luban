#!/bin/bash
# 本地 Docker Desktop 迁移沙盘（远程负载过高时的退路）；只创建 luban57-* 自建对象。
set -u
D=/Users/shgopher/Desktop/family/luban/tools/examples/5.7-vendor-lockin
R=$D/raw
mkdir -p "$R"

docker network inspect luban57-a >/dev/null 2>&1 || docker network create luban57-a
docker network inspect luban57-b >/dev/null 2>&1 || docker network create luban57-b

docker run -d --name luban57-a-db --network luban57-a \
  -e POSTGRES_PASSWORD=pgpass -p 15432:5432 postgres:16-alpine >/dev/null
for i in $(seq 1 60); do
  docker exec luban57-a-db pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done
docker exec luban57-a-db pg_isready -U postgres > "$R/01-a-ready.txt" 2>&1

docker exec -i luban57-a-db psql -U postgres > "$R/02-a-init.txt" 2>&1 <<'SQL'
CREATE ROLE app_reader LOGIN PASSWORD 'reader123';
CREATE TABLE orders (id bigserial PRIMARY KEY, sku text NOT NULL, amount numeric(12,2) NOT NULL);
INSERT INTO orders (sku, amount) SELECT 'SKU-' || g, (g % 100) + 0.5 FROM generate_series(1,1000) g;
CREATE VIEW order_summary AS SELECT sku, sum(amount) AS total FROM orders GROUP BY sku;
GRANT SELECT ON orders TO app_reader;
SQL

docker exec luban57-a-db psql -U postgres -t -A \
  -c "SELECT count(*) || '/' || sum(amount) || '/' || md5(string_agg(sku, ',' ORDER BY id)) FROM orders;" \
  > "$R/03-a-checksum.txt" 2>&1

docker exec luban57-a-db pg_dump -U postgres --data-only -t orders > "$D/data-only.sql" 2> "$R/04-dump-err.txt"
echo "data-only.sql bytes=$(wc -c < "$D/data-only.sql")" > "$R/04-dump-size.txt"
docker exec luban57-a-db pg_dump -U postgres -Fc -f /tmp/full.dump > "$R/04-dump-full.txt" 2>&1
docker cp luban57-a-db:/tmp/full.dump "$D/full.dump" >/dev/null

docker run -d --name luban57-b-db --network luban57-b \
  -e POSTGRES_PASSWORD=pgpass -p 15433:5432 postgres:16-alpine >/dev/null
for i in $(seq 1 60); do
  docker exec luban57-b-db pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done

docker exec -i luban57-b-db psql -U postgres < "$D/data-only.sql" > "$R/05-fail-dataonly.txt" 2>&1
echo "exit=$?" >> "$R/05-fail-dataonly.txt"

docker cp "$D/full.dump" luban57-b-db:/tmp/full.dump >/dev/null
docker exec luban57-b-db pg_restore -U postgres -d postgres --no-owner /tmp/full.dump > "$R/06-fail-role.txt" 2>&1
echo "exit=$?" >> "$R/06-fail-role.txt"

docker exec luban57-b-db psql -U postgres -c "CREATE ROLE app_reader LOGIN PASSWORD 'reader123';" > "$R/07-create-role.txt" 2>&1
docker exec luban57-b-db pg_restore -U postgres -d postgres --clean --if-exists /tmp/full.dump > "$R/08-restore-ok.txt" 2>&1
echo "exit=$?" >> "$R/08-restore-ok.txt"

docker exec luban57-b-db psql -U postgres -t -A \
  -c "SELECT count(*) || '/' || sum(amount) || '/' || md5(string_agg(sku, ',' ORDER BY id)) FROM orders;" \
  > "$R/09-b-checksum.txt" 2>&1

# 网络名含连字符，Go template 必须用 index，直接点号会解析失败返回空串
AIP=$(docker inspect -f '{{index .NetworkSettings.Networks "luban57-a" "IPAddress"}}' luban57-a-db)
echo "AIP=$AIP" > "$R/10-net-before.txt"
docker exec -e PGPASSWORD=pgpass luban57-b-db \
  psql -h "$AIP" -U postgres -t -A -c 'select 1' >> "$R/10-net-before.txt" 2>&1
echo "exit=$?" >> "$R/10-net-before.txt"
docker network connect luban57-a luban57-b-db > "$R/11-net-connect.txt" 2>&1
docker exec -e PGPASSWORD=pgpass luban57-b-db \
  psql -h "$AIP" -U postgres -t -A -c 'select 1' > "$R/12-net-after.txt" 2>&1
echo "exit=$?" >> "$R/12-net-after.txt"

docker stats --no-stream --format '{{.Name}} mem={{.MemUsage}} cpu={{.CPUPerc}}' \
  luban57-a-db luban57-b-db > "$R/13-dualrun.txt" 2>&1

echo SCRIPT_DONE
