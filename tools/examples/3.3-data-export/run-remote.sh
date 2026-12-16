#!/usr/bin/env bash
# 远程 Ubuntu 验证脚本：先原生 Go，再用远程 Docker 跑生产门禁与「隐性出境」沙盘。
# 只创建 /root/luban33-20261216/、luban33-net 与自建 --rm 容器；不删除任何远程既有内容。
set -u
H=/root/luban33-20261216
SHA=1ae0076b6350268a79c6a6446561751a87e5aa26046df3a656feb278dc87f880

echo "=== ENV ==="
. /etc/os-release && echo "OS=$PRETTY_NAME kernel=$(uname -r)"
go version
docker --version
echo "=== PRINCIPLE NATIVE ==="
cd "$H"
GO111MODULE=off go vet principle/main.go && GO111MODULE=off go run principle/main.go; echo "principle_exit=$?"
GO111MODULE=off go build -o "$H/bin-gate-native" production/main.go
echo "=== PRODUCTION NATIVE GOOD ==="
"$H/bin-gate-native" -policy production/policy.json -policy-sha "$SHA" -flows production/fixtures/good-flows.csv -out "$H/good-evidence.json"; echo "good_exit=$?"
echo "=== PRODUCTION NATIVE BAD ==="
"$H/bin-gate-native" -policy production/policy.json -policy-sha "$SHA" -flows production/fixtures/bad-flows.csv -out "$H/bad-evidence.json"; echo "bad_exit=$?"
echo "=== POLICY SHA LOCK ==="
"$H/bin-gate-native" -policy production/policy.json -policy-sha 0000000000000000000000000000000000000000000000000000000000000000 -flows production/fixtures/good-flows.csv -dryrun; echo "sha_lock_exit=$?"

echo "=== REMOTE DOCKER PREP ==="
docker image inspect alpine:3.20 >/dev/null 2>&1 || docker pull alpine:3.20
CGO_ENABLED=0 GOOS=linux go build -o "$H/bin-gate" production/main.go
CGO_ENABLED=0 GOOS=linux go build -o "$H/bin-receiver" production/receiver/main.go
echo "build_exit=$?"
echo "=== REMOTE DOCKER PRINCIPLE (alpine:3.20) ==="
docker run --rm -v "$H":/w -w /w alpine:3.20 ./bin-gate -policy production/policy.json -policy-sha "$SHA" -flows production/fixtures/good-flows.csv -dryrun; echo "docker_dry_exit=$?"
echo "=== REMOTE DOCKER GOOD ==="
docker run --rm -v "$H":/w -w /w alpine:3.20 ./bin-gate -policy production/policy.json -policy-sha "$SHA" -flows production/fixtures/good-flows.csv -out /w/good-evidence.json; echo "docker_good_exit=$?"
echo "=== REMOTE DOCKER BAD ==="
docker run --rm -v "$H":/w -w /w alpine:3.20 ./bin-gate -policy production/policy.json -policy-sha "$SHA" -flows production/fixtures/bad-flows.csv -out /w/bad-evidence.json; echo "docker_bad_exit=$?"

echo "=== COVERT EGRESS SANDBOX ==="
docker network inspect luban33-net >/dev/null 2>&1 || docker network create luban33-net
docker run --rm -d --name luban33-receiver --network luban33-net -v "$H":/w -w /w alpine:3.20 ./bin-receiver >/dev/null
for i in 1 2 3 4 5; do
  if docker logs luban33-receiver 2>&1 | grep -q 'RECEIVER ready'; then break; fi
  sleep 1
done
echo "--- receiver log before ---"
docker logs luban33-receiver 2>&1
echo "--- sender on same bridge ---"
docker run --rm --network luban33-net alpine:3.20 sh -c 'wget -q -O - --post-data "user_id=u-1001&phone=13800001001&ip=203.0.113.9" http://luban33-receiver:8080/ingest; echo " wget_exit=$?"'
echo "--- receiver log after ---"
docker logs luban33-receiver 2>&1
echo "--- sender with --network none ---"
docker run --rm --network none alpine:3.20 sh -c 'wget -q -O - --post-data "user_id=u-1001&phone=13800001001" http://luban33-receiver:8080/ingest; echo " wget_exit=$?"'
docker stop luban33-receiver >/dev/null && echo "receiver stopped (auto removed by --rm)"
echo "=== EVIDENCE FILES ==="
sha256sum "$H/good-evidence.json" "$H/bad-evidence.json"
echo "=== DONE ==="
