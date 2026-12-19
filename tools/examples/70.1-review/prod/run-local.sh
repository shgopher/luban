#!/usr/bin/env bash
# 一条命令在本地 Docker 复跑 70.1 生产版：MySQL 8.4.3 + Redis 8.10.2 + Go 1.27.1 + mock 机审。
# 需要本机已有镜像：mysql:8.4.3、redis:8.10.2、golang:1.27.1-bookworm。
set -euo pipefail
cd "$(dirname "$0")/.."
NET=luban701-net; MYSQL_CT=luban701-mysql; REDIS_CT=luban701-redis; APP_CT=luban701-app
cleanup() {
  docker rm -f "$APP_CT" "$MYSQL_CT" "$REDIS_CT" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  rm -rf bin
}
trap cleanup EXIT
docker rm -f "$APP_CT" "$MYSQL_CT" "$REDIS_CT" >/dev/null 2>&1 || true
docker network rm "$NET" >/dev/null 2>&1 || true
docker network create "$NET" >/dev/null
docker run -d --rm --name "$MYSQL_CT" --network "$NET" -e MYSQL_ALLOW_EMPTY_PASSWORD=yes mysql:8.4.3 >/dev/null
docker run -d --rm --name "$REDIS_CT" --network "$NET" redis:8.10.2 >/dev/null
for i in $(seq 1 90); do docker exec "$MYSQL_CT" mysqladmin ping -uroot >/dev/null 2>&1 && break; sleep 1; done
docker exec -i "$MYSQL_CT" mysql -uroot < prod/schema.sql
docker run -d --rm --name "$APP_CT" --network "$NET" -v "$PWD":/work -w /work/prod \
  -e MYSQL_DSN='root@tcp(luban701-mysql:3306)/ch70_1?parseTime=true' \
  -e REDIS_ADDR='luban701-redis:6379' \
  -e MOCKAUDIT_URL='http://127.0.0.1:9091/audit' \
  -e SELF_URL='http://127.0.0.1:8080' \
  golang:1.27.1-bookworm bash -c \
  'go build -o /work/bin/app . && go build -o /work/bin/sign ./cmd/sign && (/work/bin/app -role mockaudit -addr :9091 >/tmp/mock.log 2>&1 &) && exec /work/bin/app -role api -addr :8080' >/dev/null
for i in $(seq 1 90); do docker exec "$APP_CT" curl -sf http://127.0.0.1:8080/healthz >/dev/null 2>&1 && break; sleep 1; done
docker exec "$REDIS_CT" redis-cli FLUSHALL >/dev/null
bash prod/verify.sh
