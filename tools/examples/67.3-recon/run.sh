#!/bin/bash
# 一键复跑 67.3：原理版（golang:1.27.1-bookworm，断网）+ 生产版（mysql:8.4.3 + golang:1.27.1-bookworm）
# 需要 Docker；只创建本轮专用容器 luban673-*，结束后用 teardown.sh 清理。
set -euo pipefail
cd "$(dirname "$0")"

MYSQL_C=luban673-mysql
GO_C=luban673-go
GOMOD_V=luban673-gomod
GOCACHE_V=luban673-gocache

echo "== 0 环境 =="
uname -srm
docker --version
printf 'MySQL image: '; docker image inspect mysql:8.4.3 --format '{{.Id}}' | cut -c1-19
printf 'Go image:    '; docker image inspect golang:1.27.1-bookworm --format '{{.Id}}' | cut -c1-19

echo "== 1 原理版（golang:1.27.1-bookworm，--network none）=="
docker run --rm --network none -v "$PWD/principle":/w -w /w golang:1.27.1-bookworm \
  sh -c 'files=$(gofmt -l .); if [ -n "$files" ]; then echo "gofmt 未通过：$files"; exit 1; fi; GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

echo "== 2 起 MySQL 8.4.3、建表、灌第一窗口数据 =="
docker rm -f "$MYSQL_C" >/dev/null 2>&1 || true
docker run -d --name "$MYSQL_C" \
  -e MYSQL_ROOT_PASSWORD=recon123 -e MYSQL_DATABASE=ledger \
  -p 127.0.0.1:13306:3306 mysql:8.4.3 \
  --innodb-buffer-pool-size=64M --performance-schema=OFF --innodb-redo-log-capacity=33554432 >/dev/null
for i in $(seq 1 90); do
  docker exec "$MYSQL_C" mysqladmin ping -h127.0.0.1 -uroot -precon123 --silent >/dev/null 2>&1 && break
  sleep 1
done
docker exec "$MYSQL_C" mysql -h127.0.0.1 -uroot -precon123 -N -e "SELECT CONCAT('MySQL ', VERSION())" 2>/dev/null
my() { docker exec -i -e MYSQL_PWD=recon123 "$MYSQL_C" mysql --default-character-set=utf8mb4 -h127.0.0.1 -uroot ledger "$@"; }
my < production/schema.sql
my < production/seed_day1.sql
my -N -e "SELECT CONCAT('channel_bill 行数=', COUNT(*)) FROM channel_bill"

echo "== 3 启动 Golang 容器（Go 1.27.1，模块缓存复用）=="
docker rm -f "$GO_C" >/dev/null 2>&1 || true
docker volume create "$GOMOD_V" >/dev/null
docker volume create "$GOCACHE_V" >/dev/null
docker run -d --name "$GO_C" --network host -v "$PWD/production":/w -w /w \
  -v "$GOMOD_V":/go/pkg/mod -v "$GOCACHE_V":/root/.cache/go-build \
  -e GOPROXY=https://goproxy.cn,direct \
  golang:1.27.1-bookworm sleep 3600 >/dev/null
docker exec "$GO_C" sh -c 'cd /w && go mod download && go vet ./...'

rungo() { # $1=window  $2=1 表示 dry-run
  docker exec -e RECON_DRY_RUN="${2:-0}" "$GO_C" sh -c "cd /w && go run . -window $1"
}

echo "== 4 DRY-RUN：窗口 2026-12-17（只看计划，不写库）=="
rungo 2026-12-17 1
my -N -e "SELECT CONCAT('dry-run 后 recon_diff 行数=', COUNT(*)) FROM recon_diff"

echo "== 5 正式跑窗口 2026-12-17 =="
rungo 2026-12-17 0
my -e "SELECT trade_no, diff_type, status, first_seen, last_seen FROM recon_diff ORDER BY trade_no"

echo "== 6 同一窗口重复跑（幂等）=="
rungo 2026-12-17 0

echo "== 7 次日 T6 平台入账，跑窗口 2026-12-18 =="
my < production/seed_day2.sql
rungo 2026-12-18 0

echo "== 8 失败路径：渠道账单重复投递（比对键不唯一）=="
echo "-- 8a 直接 INSERT 重复的 T5："
set +e
my -e "INSERT INTO channel_bill (trade_no, status, amt_cents, bill_date, paid_at) VALUES ('T5','SUCCESS',800,'2026-12-17','2026-12-17 16:00:00');" 2>&1
set -e
echo "-- 8b 改用 INSERT IGNORE 重投同一行："
my -e "INSERT IGNORE INTO channel_bill (trade_no, status, amt_cents, bill_date, paid_at) VALUES ('T5','SUCCESS',800,'2026-12-17','2026-12-17 16:00:00'); SELECT ROW_COUNT() AS affected_rows;"
my -N -e "SELECT CONCAT('重复投递后 channel_bill 行数=', COUNT(*)) FROM channel_bill"
echo "-- 8c 重复投递后再跑一次窗口 2026-12-18，挂账池不应变化："
rungo 2026-12-18 0

echo "== 9 收尾：挂账池与运行记录 =="
my -e "SELECT trade_no, diff_type, status, action, first_seen, last_seen FROM recon_diff ORDER BY trade_no"
my -e "SELECT id, window_date, matched_cnt, long_cnt, short_cnt, amt_cnt, status_cnt, time_diff_cnt, new_cnt FROM recon_run ORDER BY id"