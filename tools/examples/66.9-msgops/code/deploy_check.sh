#!/usr/bin/env bash
# 66.9 生产版：Redis 8.10.2 存消息日志、编辑/删除叠加状态、倒排索引、ACL 与多端增量
# 在宿主机执行（需要本机有 redis-cli）
set -u
cd "$(dirname "$0")"
R="redis-cli -p 16389"
$R flushall >/dev/null

# search <conv> <uid> <token>：先查成员表，再查索引，再过滤墓碑与其他会话
search() {
  local conv=$1 uid=$2 tok=$3
  if [ "$($R sismember "acl:$conv" "$uid")" != "1" ]; then echo ""; return; fi
  local out=""
  for id in $($R smembers "idx:$conv:$tok"); do
    [ "$($R hget "msg:$id" conv)" = "$conv" ] || continue
    [ "$($R hget "msg:$id" deleted)" = "1" ] && continue
    out="$out $id"
  done
  echo "$out" | xargs
}

echo "## 1) 写入日志：m1..m3 进会话 g1 的日志（ZSET score=seq），并建倒排索引"
$R zadd conv:g1:log 1 m1 2 m2 3 m3 >/dev/null
$R hset msg:m1 conv g1 from u1 text "合同已经发你了" ver 1 deleted 0 >/dev/null
$R hset msg:m2 conv g1 from u1 text "合同金额改一下" ver 1 deleted 0 >/dev/null
$R hset msg:m3 conv g1 from u2 text "收到合同" ver 1 deleted 0 >/dev/null
$R sadd acl:g1 u1 u2 >/dev/null
$R sadd acl:g2 u1 u3 >/dev/null
$R sadd idx:g1:合同 m1 m2 m3 >/dev/null
$R sadd idx:g1:改一 m2 >/dev/null
$R sadd idx:g1:一下 m2 >/dev/null
$R sadd idx:g1:收到 m3 >/dev/null
echo "u1 在 g1 搜「合同」→ [$(search g1 u1 合同)]"

echo "## 2) 编辑 m2：Lua 原子校验“没被删”再改正文与版本，旧词摘掉、新词写入"
$R hset msghist:m2:1 text "合同金额改一下" >/dev/null
echo "edit m2 返回版本 -> $($R --eval edit_msg.lua msg:m2 , "合同金额改成 3 万" 2)"
$R srem idx:g1:改一 m2 >/dev/null
$R sadd idx:g1:3万 m2 >/dev/null
echo "搜「改一」→ [$(search g1 u1 改一)]；搜「3万」→ [$(search g1 u1 3万)]"
echo "搜「合同」→ [$(search g1 u1 合同)]；日志行数 zcard -> $($R zcard conv:g1:log)"

echo "## 3) 删除 m3：打墓碑 deleted=1，索引留着但搜索必须过滤"
$R hset msg:m3 deleted 1 >/dev/null
echo "索引原始 SMEMBERS「合同」-> $($R smembers idx:g1:合同 | tr '\n' ' ')"
echo "过滤墓碑后搜「合同」→ [$(search g1 u1 合同)]"

echo "## 4) 转发 m1 到 g2（m5）：新消息 + 记来源，不改 g1 的索引"
$R zadd conv:g2:log 1 m5 >/dev/null
$R hset msg:m5 conv g2 from u1 text "合同已经发你了" ver 1 deleted 0 forward_from m1 >/dev/null
$R sadd idx:g2:合同 m5 >/dev/null
echo "g1 搜「合同」→ [$(search g1 u1 合同)]"
echo "u3 在 g2 搜「合同」→ [$(search g2 u3 合同)]"

echo "## 5) 越权过滤：u4 不在 g1，成员表先拦；全局索引不拦就会泄漏"
$R sadd idx:all:合同 m1 m2 m3 m5 >/dev/null
echo "u4 在 g1 搜「合同」→ [$(search g1 u4 合同)]"
echo "错误做法（直接查全局索引、不查成员表）→ $($R scard idx:all:合同) 条"

echo "## 6) 回复 / 置顶 / 收藏：都只存指针，不复制正文"
$R zadd conv:g1:log 4 m4 >/dev/null
$R hset msg:m4 conv g1 from u2 text "好的" ver 1 deleted 0 reply_to m2 >/dev/null
$R sadd pin:g1 m1 >/dev/null
$R sadd fav:u2 m2 >/dev/null
echo "m4 reply_to -> $($R hget msg:m4 reply_to)；pin:g1 -> $($R smembers pin:g1 | tr '\n' ' ')；fav:u2 -> $($R smembers fav:u2 | tr '\n' ' ')"
echo "收藏的 m2 当前版本 -> v$($R hget msg:m2 ver)，正文 -> $($R hget msg:m2 text)"

echo "## 7) 多端同步：操作日志 ZSET，设备游标 3 拉增量"
$R zadd chan:g1 1 "edit:m2" 2 "delete:m3" 3 "forward:m5" 4 "reply:m4" 5 "pin:m1" >/dev/null
echo "游标 3 之后 -> $($R zrangebyscore chan:g1 '(3' +inf | tr '\n' ' ')"

echo "## 8) 失败路径 1：已删除的消息不能再编辑"
echo "edit m3（deleted=1）返回 -> $($R --eval edit_msg.lua msg:m3 , "偷改" 2)"
echo "m3 正文仍为 -> $($R hget msg:m3 text)"

echo "## 9) 失败路径 2：编辑成功但漏摘旧索引，搜索仍命中旧词"
$R sadd idx:g1:改一 m2 >/dev/null
echo "脏索引下搜「改一」→ [$(search g1 u1 改一)]（应只有新词命中，旧词不该有）"
# 修复：按消息当前正文重算该消息的 token（示意：删掉脏的旧词）
$R srem idx:g1:改一 m2 >/dev/null
echo "重算索引后搜「改一」→ [$(search g1 u1 改一)]"

echo "## 10) 可退开关：search:mode index → scan（索引故障时退回扫日志）"
$R set search:mode index >/dev/null
echo "当前搜索模式 -> $($R get search:mode)"
$R set search:mode scan >/dev/null
echo "回滚后搜索模式 -> $($R get search:mode)"