#!/bin/bash
# 一键复跑 67.9-pricing 原理版 + 生产版（需要 Docker）。
set -euo pipefail
cd "$(dirname "$0")"

GO_IMAGE="${GO_IMAGE:-golang:1.27.1-bookworm}"
MYSQL_IMAGE="${MYSQL_IMAGE:-mysql:8.4.3}"

echo "== 1/2 原理版（$GO_IMAGE, --network none）=="
docker run --rm --network none -v "$PWD/principle":/w -w /w "$GO_IMAGE" \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

echo "== 2/2 生产版（$MYSQL_IMAGE）=="
docker rm -fv luban679-mysql >/dev/null 2>&1 || true
docker run -d --name luban679-mysql -p 127.0.0.1:13314:3306 \
  -e MYSQL_ROOT_PASSWORD=pricing679 -e MYSQL_DATABASE=pricing_db \
  "$MYSQL_IMAGE" --skip-log-bin \
  --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci >/dev/null
trap 'docker rm -fv luban679-mysql >/dev/null 2>&1 || true' EXIT
for _ in $(seq 1 90); do
  docker exec luban679-mysql mysqladmin ping -h127.0.0.1 -uroot -ppricing679 --silent >/dev/null 2>&1 && break
  sleep 1
done
docker run --rm --network host -v "$PWD/code":/w -w /w "$MYSQL_IMAGE" \
  bash -c 'bash deploy_check.sh'
