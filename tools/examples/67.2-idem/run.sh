#!/usr/bin/env bash
# 67.2 一键复现：原理版（Go 标准库，断网容器）+ 生产版（MySQL 8.4.3 容器）
set -euo pipefail
cd "$(dirname "$0")"

C=luban672-mysql
PASS=luban672

echo "== 1. 原理版（golang:1.27.1-bookworm，--network none）=="
docker run --rm --network none -v "$PWD/principle":/w -w /w golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

echo
echo "== 2. 生产版（mysql:8.4.3）=="
docker rm -f "$C" >/dev/null 2>&1 || true
docker run -d --name "$C" \
  -e MYSQL_ROOT_PASSWORD="$PASS" -e MYSQL_DATABASE=luban672 \
  -p 127.0.0.1:13307:3306 --cpus=1 --memory=512m mysql:8.4.3 >/dev/null
for _ in $(seq 1 120); do
  if docker exec -e MYSQL_PWD="$PASS" "$C" mysql -uroot -e 'SELECT 1' >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

bash code/deploy_check.sh

echo
echo "== 3. 清理 =="
bash teardown.sh