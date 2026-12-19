#!/bin/sh
# 72.3 远程验证：Go 原理版 + 全量实测 + PostgreSQL 16 + ISO/CLDR 交叉
set -x
cd /root/luban723 || exit 1
GO="golang:1.27.1-bookworm"

docker run --rm -v /root/luban723:/w -w /w/code -e GOTOOLCHAIN=local "$GO" go version > logs/remote-go-version.txt 2>&1
echo "gv_rc=$?"

docker run --rm -v /root/luban723:/w -w /w/code -e GOTOOLCHAIN=local "$GO" go run ./principle > logs/remote-principle.txt 2>&1
echo "principle_rc=$?"

docker run --rm -v /root/luban723:/w -w /w/code -e GOTOOLCHAIN=local "$GO" go run ./cmd/money > logs/remote-money-all.txt 2>&1
echo "money_rc=$?"

docker run --rm -v /root/luban723:/w -w /w/code -e GOTOOLCHAIN=local "$GO" go run ./cmd/fx ../raw/ecb-hist-90d.xml ../raw/erapi-usd.json > logs/remote-fx.txt 2>&1
echo "fx_rc=$?"

docker run --rm -v /root/luban723:/w -w /w/code "$GO" gofmt -l . > logs/remote-gofmt.txt 2>&1
echo "gofmt_rc=$?"
docker run --rm -v /root/luban723:/w -w /w/code -e GOTOOLCHAIN=local "$GO" go vet ./... > logs/remote-vet.txt 2>&1
echo "vet_rc=$?"

docker rm -f luban723-pg > /dev/null 2>&1
docker run -d --rm --name luban723-pg -e POSTGRES_PASSWORD=pg -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16-alpine > /dev/null
sleep 15
docker exec -i luban723-pg psql -U postgres -f - < code/c-postgres.sql > logs/remote-postgres.txt 2>&1
echo "pg_rc=$?"
docker exec luban723-pg psql -U postgres -tAc "select version()" > logs/remote-pg-version.txt 2>&1
docker rm -f luban723-pg > /dev/null 2>&1

python3 iso-check.py > logs/remote-iso.txt 2>&1
echo "iso_rc=$?"
echo DONE > logs/STATUS