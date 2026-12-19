#!/bin/bash
# 一键复跑 67.1 原理版 + 生产版（需要 Docker）
set -euo pipefail
cd "$(dirname "$0")"

echo "== 1/2 原理版（golang:1.27.1-bookworm, --network none）=="
docker run --rm --network none -v "$PWD/principle":/w -w /w golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

echo "== 2/2 生产版（mysql:8.4.13）=="
docker rm -f luban671-mysql >/dev/null 2>&1 || true
docker run -d --name luban671-mysql -e MYSQL_ROOT_PASSWORD=luban671 \
  -p 127.0.0.1:13367:3306 mysql:8.4.13 \
  --innodb-buffer-pool-size=64M --skip-log-bin --performance-schema=OFF
trap 'docker rm -f luban671-mysql >/dev/null 2>&1 || true' EXIT
for i in $(seq 1 90); do
  if docker exec -e MYSQL_PWD=luban671 luban671-mysql \
      mysql -h127.0.0.1 -uroot -e 'SELECT 1' >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done
docker run --rm --network host -v "$PWD/code":/w -w /w mysql:8.4.13 \
  bash deploy_check.sh