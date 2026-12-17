#!/usr/bin/env bash
# 两条失败路径：1) 新服务边界 bug 被快照抓住并回退；2) 删测试被覆盖率棘轮拦住。
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

echo "== 失败路径 1：新服务把 >= 写成 >（BUGGY=1），灰度 50% 时回放快照 =="
docker rm -f luban589-modern >/dev/null
docker run -d --name luban589-modern --network "$NET" -e BUGGY=1 luban589-modern:1.0 >/dev/null
set_edge v2-50-canary.conf
set +e
replay -mode check -target http://luban589-edge:8080 -golden /work/golden.jsonl
rc=$?
set -e
echo "回放退出码: $rc"
echo "--> 止血：门面切回 100% 旧系统"
set_edge v1-100-legacy.conf
replay -mode check -target http://luban589-edge:8080 -golden /work/golden.jsonl
echo "恢复后退出码: 0"
echo "--> 重启正常的新服务（撤掉 BUGGY=1）"
docker rm -f luban589-modern >/dev/null
docker run -d --name luban589-modern --network "$NET" luban589-modern:1.0 >/dev/null
sleep 1

echo
echo "== 失败路径 2：删掉边界测试，覆盖率棘轮拦住 =="
bash ratchet.sh
echo "--> 模拟删测试：mv modern/buggy_test.go modern/buggy_test.go.bak"
mv modern/buggy_test.go modern/buggy_test.go.bak
set +e
bash ratchet.sh
rc=$?
set -e
echo "棘轮退出码: $rc"
mv modern/buggy_test.go.bak modern/buggy_test.go
echo "--> 恢复测试后再跑一次"
bash ratchet.sh
