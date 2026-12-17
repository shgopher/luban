#!/bin/sh
# 远程 Ubuntu 24.04.1 / Docker 29.10.2 上的完整验证脚本。
# 在 /root/luban5353 目录下执行：sh run-remote.sh > raw/01-remote-native.log 2>&1
set -u
BASE=/root/luban5353
NET=luban5353-net
BROKER=http://luban5353-broker:9292
CLI="docker run --rm --network $NET -v $BASE:/work -w /work pactfoundation/pact-broker-cli:1.0.1-alpine"

echo "===== ENV ====="
uname -a
docker version --format 'docker={{.Server.Version}}'
go version

echo "===== PRINCIPLE: native go test (PASS) ====="
cd $BASE/principle
go test -v ./...
echo "rc=$?"

echo "===== PRINCIPLE: renamed field -> FAIL ====="
PROVIDER_BODY='{"id":42,"status":"paid","total_cents":199900,"trace_id":"t-7"}' go test -v ./... 2>&1
echo "rc=$?"

echo "===== PRINCIPLE: docker golang:1.24-alpine ====="
docker run --rm --network $NET -v $BASE:/work -w /work/principle golang:1.24-alpine go test -v ./... 2>&1
echo "rc=$?"

echo "===== PUBLISH CONSUMER PACTS ====="
cd $BASE
$CLI publish --broker-base-url $BROKER --consumer-app-version v1 --branch main pacts/web-order-api-v1.json
echo "rc=$?"
$CLI publish --broker-base-url $BROKER --consumer-app-version v2 --branch main pacts/web-order-api-v2.json
echo "rc=$?"

echo "===== PROVIDER VERIFICATION: p1 vs v1 (success) ====="
cd $BASE/verify
go run . "$BROKER/pacts/provider/order-api/consumer/web/version/v1" p1 \
  '{"id":42,"status":"paid","total":1999,"trace_id":"t-7"}' http://ci.local/build/101
echo "rc=$?"

echo "===== PROVIDER VERIFICATION: p1 vs v2 (failure) ====="
go run . "$BROKER/pacts/provider/order-api/consumer/web/version/v2" p1 \
  '{"id":42,"status":"paid","total":1999,"trace_id":"t-7"}' http://ci.local/build/102
echo "rc=$?"

echo "===== PROVIDER VERIFICATION: p2 vs v2 (success) ====="
go run . "$BROKER/pacts/provider/order-api/consumer/web/version/v2" p2 \
  '{"id":42,"status":"paid","total_cents":199900,"trace_id":"t-7"}' http://ci.local/build/103
echo "rc=$?"

echo "===== PROVIDER VERIFICATION: p2 vs v1 (failure) ====="
go run . "$BROKER/pacts/provider/order-api/consumer/web/version/v1" p2 \
  '{"id":42,"status":"paid","total_cents":199900,"trace_id":"t-7"}' http://ci.local/build/104
echo "rc=$?"

echo "===== ENVIRONMENTS ====="
$CLI list-environments
echo "===== RECORD DEPLOY: web v1 -> production ====="
$CLI record-deployment --pacticipant web --version v1 --environment production
echo "===== CAN-I-DEPLOY: order-api p1 (expect 0) ====="
$CLI can-i-deploy --pacticipant order-api --version p1 --to-environment production
echo "rc=$?"

echo "===== RECORD DEPLOY: web v2 -> production ====="
$CLI record-deployment --pacticipant web --version v2 --environment production
echo "===== CAN-I-DEPLOY: order-api p1 after consumer upgrade (expect 1) ====="
$CLI can-i-deploy --pacticipant order-api --version p1 --to-environment production
echo "rc=$?"
echo "===== CAN-I-DEPLOY: order-api p2 after consumer upgrade (expect 0) ====="
$CLI can-i-deploy --pacticipant order-api --version p2 --to-environment production
echo "rc=$?"

echo "===== ROLLBACK: record-undeployment web v2 ====="
$CLI record-undeployment --pacticipant web --version v2 --environment production
echo "===== CAN-I-DEPLOY: order-api p2 after rollback (expect 1) ====="
$CLI can-i-deploy --pacticipant order-api --version p2 --to-environment production
echo "rc=$?"

echo "===== FAILURE PATH: broker unreachable ====="
$CLI list-pacticipants --broker-base-url http://127.0.0.1:1 2>&1
echo "rc=$?"
echo "===== DONE ====="
