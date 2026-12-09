#!/usr/bin/env bash
# 49.1 示例自检：建库、灌数据、跑对账、验约束、跑状态机。
# 运行：bash verify.sh
set -euo pipefail
cd "$(dirname "$0")"

rm -f acct.db
sqlite3 acct.db < schema.sql
sqlite3 acct.db < seed.sql

echo "== 对账输出 =="
out=$(sqlite3 -header -column acct.db < audit.sql)
echo "$out"

echo
echo "== 断言 =="
# ① 只有 bob（disabled 且 Passkey 未吊销）
[ "$(grep -c '01H8B000000000000000000B' <<<"$out")" -eq 1 ] || { echo "FAIL: ① 应命中 01H8B"; exit 1; }
# ② 只有 01H8D：有手机号、无有效凭证；已注销的 01H8C 不应出现
grep -q '01H8D000000000000000000D .*pending .*phone' <<<"$out" || { echo "FAIL: ② 应命中 01H8D"; exit 1; }
grep -q '01H8C000000000000000000C' <<<"$out" && { echo "FAIL: ② 不应包含已注销账号"; exit 1; }
# ③ 待激活 14 天
grep -q '2026-01-05T07:30:00Z *14' <<<"$out" || { echo "FAIL: ③ 应为 14 天"; exit 1; }
# ④ 僵尸账号 157 天
grep -q '2025-08-15T21:09:00Z *157' <<<"$out" || { echo "FAIL: ④ 应为 157 天"; exit 1; }
# ⑤ 孤儿员工账号：只有 01H8F
grep -q '01H8F000000000000000000F  active' <<<"$out" || { echo "FAIL: ⑤ 应命中 01H8F"; exit 1; }
# ⑥ 漏开户：E003
grep -q 'E003    active' <<<"$out" || { echo "FAIL: ⑥ 应命中 E003"; exit 1; }

# 在用手机号唯一：重复插入必须被拒
if sqlite3 acct.db "INSERT INTO identity(uid,type,value,verified,created_at)
  VALUES('01H8D000000000000000000D','phone','+8613800000001',0,'2026-01-10T00:00:00Z');" 2>/dev/null; then
  echo "FAIL: 重复的在用手机号应被唯一索引拒绝"; exit 1
fi
echo "OK: 在用手机号重复被拒"

# 已回收手机号可以给下一个人：部分唯一索引只在 released_at IS NULL 时生效
sqlite3 acct.db "INSERT INTO account(uid,kind,status,created_at) VALUES('01H8Z000000000000000000Z','consumer','pending','2026-01-12T00:00:00Z');
INSERT INTO identity(uid,type,value,verified,created_at) VALUES('01H8Z000000000000000000Z','phone','+8613800000003',0,'2026-01-12T00:00:00Z');"
[ "$(sqlite3 acct.db "SELECT count(*) FROM identity WHERE value='+8613800000003';")" -eq 2 ] || { echo "FAIL: 回收号码应可复用且保留历史行"; exit 1; }
echo "OK: 已回收手机号可复用，历史行保留"

# SQLite 的 FK 默认关闭：同一连接不 PRAGMA 就能插进孤儿凭证
if sqlite3 acct.db "INSERT INTO credential(uid,type,secret,created_at) VALUES('NOPE','password','x','2026-01-12T00:00:00Z');" 2>/dev/null; then
  echo "注意: 未开 FK 时孤儿凭证可插入（这正是坑）"
  sqlite3 acct.db "DELETE FROM credential WHERE uid='NOPE';"
fi
if sqlite3 acct.db "PRAGMA foreign_keys=ON; INSERT INTO credential(uid,type,secret,created_at) VALUES('NOPE','password','x','2026-01-12T00:00:00Z');" 2>/dev/null; then
  echo "FAIL: 开 FK 后孤儿凭证应被拒"; exit 1
fi
echo "OK: 开 FK 后孤儿凭证被拒"

echo
echo "== 状态机 =="
GOCACHE="${GOCACHE:-$(mktemp -d)}" go run state.go | tee /tmp/49.1-state.out
grep -q '合法边 9 条' /tmp/49.1-state.out || { echo "FAIL: 边数应为 9"; exit 1; }
grep -q '没有挂副作用的边： \[\]' /tmp/49.1-state.out || { echo "FAIL: 每条边都应有副作用"; exit 1; }

rm -f acct.db
echo
echo "全部通过"
