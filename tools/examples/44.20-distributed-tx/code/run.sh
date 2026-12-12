#!/usr/bin/env bash
# 44.20 生产版：真实 Redis KV + Go 客户端，四个场景 + 三条失败路径。
# 不删除任何 Redis key：所有 key 自带 TTL，实验结束自然过期。
set -u
BIN="$(cd "$(dirname "$0")" && pwd)/luban4420"
if [ ! -x "$BIN" ]; then
  (cd "$(dirname "$0")" && GOFLAGS=-p=1 go build -o luban4420 .) || exit 1
fi
ADDR=${ADDR:-127.0.0.1:33220}
run() { echo "--- $* ---"; "$BIN" -redis "$ADDR" "$@"; printf 'RC=%d\n' "$?"; }

echo "=== 0 环境 ==="
redis-cli -p 33220 INFO server | grep -E '^(redis_version|os):' | tr -d '\r'

echo "=== 1 成功提交：两个键，主键提交后读者看到新值 ==="
run -cmd write -txn T200 -primary acct:2 -keys acct:1,acct:2 -vals 扣100,加100 -ttl 20
run -cmd commit -txn T200 -primary acct:2 -ts 100
run -cmd get -txn T200 acct:1
run -cmd get -txn T200 acct:2

echo "=== 2 failpoint：prewrite 后写者崩溃，主键锁未过期，读者阻塞 ==="
FAIL_AFTER_PREWRITE=1 run -cmd write -txn T201 -primary acct:2 -keys acct:1,acct:2 -vals 扣200,加200 -ttl 4
run -cmd get -txn T201 acct:1
run -cmd ttl acct:2

echo "=== 3 TTL 到期：锁被 Redis 自动清掉，读者回滚 ==="
sleep 5
run -cmd ttl acct:2
run -cmd get -txn T201 acct:1

echo "=== 4 提交主键后崩溃：读者前滚从键 ==="
run -cmd write -txn T202 -primary acct:2 -keys acct:1,acct:2 -vals 扣300,加300 -ttl 4
run -cmd commit -txn T202 -primary acct:2 -ts 102
run -cmd get -txn T202 acct:1

echo "=== 5 失败路径 ==="
run -cmd commit -txn T999 -primary acct:1 -ts 999                          # 不是锁持有者
run -cmd write -txn T204 -primary acct:2 -keys acct:1 -vals 扣400 -ttl 20  # 先持锁
run -cmd write -txn T206 -primary acct:2 -keys acct:1 -vals 扣600 -ttl 4   # 写写冲突（T204 持锁）
ADDR=127.0.0.1:33999 run -cmd get acct:1                                   # Redis 不可达
DRY_RUN=1 run -cmd write -txn T205 -primary acct:2 -keys acct:1 -vals 扣500 -ttl 4  # 可退：dry-run 不写
