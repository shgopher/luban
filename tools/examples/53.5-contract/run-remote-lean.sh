#!/bin/sh
# 远程 Ubuntu 24.04.1 / Docker 29.10.2 验证脚本（先本地编译静态二进制，再进容器跑，避开并发编译争用）
set -u
B=/root/luban5353
NET=luban5353-net
BR=http://luban5353-broker:9292
CLI="docker run --rm --network $NET -v $B:/work -w /work -e PACT_BROKER_BASE_URL=$BR pactfoundation/pact-broker-cli:1.0.1-alpine"
CI="can-i-deploy --retry-while-unknown 0 --retries 1"

echo "===== ENV ====="
uname -a
docker version --format 'docker={{.Server.Version}}'
go version

echo "===== BUILD STATIC BINARIES ====="
cd $B/principle && CGO_ENABLED=0 go test -c -o contract.test . && echo "contract.test built"
cd $B/verify && CGO_ENABLED=0 go build -o verify . && echo "verify built"

echo "===== PRINCIPLE native PASS ====="
cd $B/principle && ./contract.test -test.v 2>&1
echo "rc=$?"
echo "===== PRINCIPLE native FAIL (字段改名) ====="
cd $B/principle && PROVIDER_BODY='{"id":42,"status":"paid","total_cents":199900,"trace_id":"t-7"}' ./contract.test -test.v 2>&1
echo "rc=$?"
echo "===== PRINCIPLE docker alpine:3.20 ====="
docker run --rm -v $B:/work -w /work/principle alpine:3.20 ./contract.test -test.v 2>&1
echo "rc=$?"

echo "===== PUBLISH PACTS ====="
cd $B
$CLI publish --broker-base-url $BR --consumer-app-version v1 --branch main pacts/web-order-api-v1.json 2>&1
echo "rc=$?"
$CLI publish --broker-base-url $BR --consumer-app-version v2 --branch main pacts/web-order-api-v2.json 2>&1
echo "rc=$?"

echo "===== VERIFY p1 vs v1 (success) ====="
cd $B/verify && ./verify http://127.0.0.1:9292/pacts/provider/order-api/consumer/web/version/v1 p1 '{"id":42,"status":"paid","total":1999,"trace_id":"t-7"}' http://ci.local/build/101 2>&1
echo "rc=$?"
echo "===== VERIFY p1 vs v2 (failure) ====="
./verify http://127.0.0.1:9292/pacts/provider/order-api/consumer/web/version/v2 p1 '{"id":42,"status":"paid","total":1999,"trace_id":"t-7"}' http://ci.local/build/102 2>&1
echo "rc=$?"
echo "===== VERIFY p2 vs v2 (success) ====="
./verify http://127.0.0.1:9292/pacts/provider/order-api/consumer/web/version/v2 p2 '{"id":42,"status":"paid","total_cents":199900,"trace_id":"t-7"}' http://ci.local/build/103 2>&1
echo "rc=$?"
echo "===== VERIFY p2 vs v1 (failure) ====="
./verify http://127.0.0.1:9292/pacts/provider/order-api/consumer/web/version/v1 p2 '{"id":42,"status":"paid","total_cents":199900,"trace_id":"t-7"}' http://ci.local/build/104 2>&1
echo "rc=$?"

echo "===== VERIFY in Docker (broker network name) ====="
docker run --rm --network $NET -v $B:/work -w /work/verify alpine:3.20 ./verify $BR/pacts/provider/order-api/consumer/web/version/v2 p2 '{"id":42,"status":"paid","total_cents":199900}' http://ci.local/build/105 2>&1
echo "rc=$?"

echo "===== ENVIRONMENTS ====="
$CLI list-environments 2>&1 | head -20
echo "===== DEPLOY web v1 ====="
$CLI record-deployment --pacticipant web --version v1 --environment production 2>&1
echo "rc=$?"
echo "===== CAN-I-DEPLOY p1 (expect 0) ====="
$CLI $CI --pacticipant order-api --version p1 --to-environment production 2>&1
echo "rc=$?"
echo "===== DEPLOY web v2 ====="
$CLI record-deployment --pacticipant web --version v2 --environment production 2>&1
echo "rc=$?"
echo "===== CAN-I-DEPLOY p1 after consumer upgrade (expect 1) ====="
$CLI $CI --pacticipant order-api --version p1 --to-environment production 2>&1
echo "rc=$?"
echo "===== CAN-I-DEPLOY p2 after consumer upgrade (expect 0) ====="
$CLI $CI --pacticipant order-api --version p2 --to-environment production 2>&1
echo "rc=$?"
echo "===== CAN-I-DEPLOY p2 dry-run (expect 0, no state change) ====="
$CLI $CI --pacticipant order-api --version p2 --to-environment production --dry-run 2>&1 | head -12
echo "rc=$?"
echo "===== ROLLBACK: consumer web 退回 v1（重新 record-deployment 会自动下线 v2） ====="
$CLI record-deployment --pacticipant web --version v1 --environment production 2>&1
echo "rc=$?"
echo "===== CAN-I-DEPLOY p2 after rollback (expect 1) ====="
$CLI $CI --pacticipant order-api --version p2 --to-environment production 2>&1
echo "rc=$?"
echo "===== CAN-I-DEPLOY p1 after rollback (expect 0) ====="
$CLI $CI --pacticipant order-api --version p1 --to-environment production 2>&1
echo "rc=$?"

echo "===== FAILURE: broker unreachable ====="
$CLI list-pacticipants --broker-base-url http://127.0.0.1:1 --retries 1 > /tmp/luban5353-unreachable.txt 2>&1
echo "rc=$?"
head -8 /tmp/luban5353-unreachable.txt
echo "===== DONE ====="
