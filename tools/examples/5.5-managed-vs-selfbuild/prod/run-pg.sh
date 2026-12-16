#!/bin/bash
# 5.5 生产版：自建 PostgreSQL 的「备份—误删—恢复演练」全流程。
# 真实组件：Docker + postgres:16-alpine。只操作本脚本自建的容器与目录，不动任何既有对象。
# 用法：bash run-pg.sh            （在装有 docker 的机器上运行）
set -u
NAME=luban55-pg
WORK="${WORK:-/tmp/luban55-pg}"

echo "=== ENV ==="
docker --version
docker image inspect postgres:16-alpine --format 'IMAGE_ID={{.Id}} CREATED={{.Created}}' 2>/dev/null || echo "image not local yet"

echo "=== STEP 1 起自建库（只有你负责：设密码、选镜像版本、挂目录）==="
docker rm -f "$NAME" >/dev/null 2>&1 || true
mkdir -p "$WORK"
docker run -d --name "$NAME" -e POSTGRES_PASSWORD=demo_pass_55 postgres:16-alpine >/dev/null
for i in $(seq 1 40); do
  docker exec "$NAME" pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 0.5
done
docker exec "$NAME" pg_isready -U postgres
docker exec "$NAME" psql -U postgres -tAc "SHOW server_version;"

echo "=== STEP 2控制权：自建能改任何参数（托管只能在参数组允许的范围内改）==="
echo "before: $(docker exec "$NAME" psql -U postgres -tAc 'SHOW shared_buffers;')"
docker exec "$NAME" psql -U postgres -c "ALTER SYSTEM SET shared_buffers='64MB';" >/dev/null
echo "ALTER SYSTEM 已写入配置；需重启才生效（自建要自己安排重启窗口）"
docker restart "$NAME" >/dev/null
for i in $(seq 1 40); do
  docker exec "$NAME" pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 0.5
done
echo "after restart: $(docker exec "$NAME" psql -U postgres -tAc 'SHOW shared_buffers;')"

echo "=== STEP 3 建数据（业务表；GORM 的 db.Create(&Order{}) 落到这样的表）==="
docker exec "$NAME" psql -U postgres -c "CREATE TABLE orders(id serial PRIMARY KEY, note text);" >/dev/null
docker exec "$NAME" psql -U postgres -c "INSERT INTO orders(note) VALUES ('paid-1001'),('paid-1002');" >/dev/null
docker exec "$NAME" psql -U postgres -c "SELECT * FROM orders;"

echo "=== STEP 4 备份：自建要自己写定时与落盘（托管厂商替你做这一步）==="
docker exec "$NAME" pg_dump -U postgres -Fc postgres > "$WORK/backup.dump"
ls -l "$WORK/backup.dump"

echo "=== STEP 5 误删：模拟线上删表 ==="
docker exec "$NAME" psql -U postgres -c "DROP TABLE orders;" >/dev/null
docker exec "$NAME" psql -U postgres -c "SELECT * FROM orders;" 2>&1 || true

echo "=== STEP 6 恢复演练：这一步永远是你的（托管也替不了）==="
docker cp "$WORK/backup.dump" "$NAME:/tmp/backup.dump" >/dev/null
docker exec "$NAME" pg_restore -U postgres -d postgres -Fc /tmp/backup.dump 2>&1 || true
docker exec "$NAME" psql -U postgres -c "SELECT * FROM orders;"

echo "=== FAIL 1 备份文件损坏 → 恢复失败（要能认出这个错）==="
printf 'not-a-pg-dump' > "$WORK/corrupt.dump"
docker cp "$WORK/corrupt.dump" "$NAME:/tmp/corrupt.dump" >/dev/null
docker exec "$NAME" pg_restore -U postgres -d postgres -Fc /tmp/corrupt.dump 2>&1 || true

echo "=== FAIL 2 口令错误 → 连不上（控制权在你，责任也在你）==="
echo "注：镜像对 127.0.0.1 默认 trust；走容器桥接 IP 才触发 scram-sha-256 口令校验"
docker exec "$NAME" sh -c 'IP=$(hostname -i); echo "connecting to $IP"; PGPASSFILE=/dev/null PGPASSWORD=wrong_pass psql -U postgres -h "$IP" -c "SELECT 1;"' 2>&1 || true

echo "=== ROLLBACK 可退：只删本脚本自建的容器与临时目录 ==="
docker rm -f "$NAME" >/dev/null && echo "container $NAME removed"
echo "WORK dir kept at $WORK (手工确认后再删；本脚本不删任何既有数据)"
