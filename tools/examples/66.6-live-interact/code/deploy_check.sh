#!/usr/bin/env bash
# 66.6 增补：Redis 8.10.2 跑通弹幕限流合批、送礼幂等与连麦麦位
set -u
cd "$(dirname "$0")"
R="redis-cli -p 16392"
$R flushall >/dev/null

echo "## 1) 弹幕限流：1s 涌入 500 条，容量 200/s"
echo "danmaku.lua -> $($R --eval danmaku.lua danmaku:room1 , 1700000000000 1000 200 500 | tr '\n' ' ')"
# 合批：把 200 条放进取缓冲，用 LPOP count 每 200ms 取 40 条
$R eval "for i=1,200 do redis.call('RPUSH','dm:buf:room1','m'..i) end return 1" 0 >/dev/null
echo "缓冲条数 -> $($R llen dm:buf:room1)，首轮 LPOP 40 → $($R lpop dm:buf:room1 40 | wc -l | tr -d ' ') 条（共 5 轮）"

echo "## 2) 送礼幂等：同一单号 g1 连调 3 次"
$R set balance:u2 1000 >/dev/null
$R set balance:u3 1000 >/dev/null
$R set balance:u4 500 >/dev/null
echo "g1 第 1 次 -> $($R --eval gift.lua gift:order:g1 balance:u2 rank:room1 ledger:room1 , g1 u2 100)"
echo "g1 第 2 次 -> $($R --eval gift.lua gift:order:g1 balance:u2 rank:room1 ledger:room1 , g1 u2 100)"
echo "g1 第 3 次 -> $($R --eval gift.lua gift:order:g1 balance:u2 rank:room1 ledger:room1 , g1 u2 100)"
echo "余额 u2 -> $($R get balance:u2)，账本 -> $($R llen ledger:room1) 条，榜单 u2 分 -> $($R zscore rank:room1 u2)"
echo "g2（u3,100）-> $($R --eval gift.lua gift:order:g2 balance:u3 rank:room1 ledger:room1 , g2 u3 100)"
echo "g3（u4 只有 500 却送 1000）-> $($R --eval gift.lua gift:order:g3 balance:u4 rank:room1 ledger:room1 , g3 u4 1000)，余额 u4 -> $($R get balance:u4)"
echo "榜单 -> $($R zrevrange rank:room1 0 -1 withscores | tr '\n' ' ')"

echo "## 3) 连麦麦位：5 个申请争 3 个位"
for i in 1 2 3 4 5; do $R hset host:req:r$i uid u$i state pending >/dev/null; done
for i in 1 2 3 4 5; do echo "同意 r$i -> $($R --eval host.lua host:req:r$i host:room1:slots , u$i 3)"; done
echo "重复同意 r1 -> $($R --eval host.lua host:req:r1 host:room1:slots , u1 3)"
echo "麦位集合 -> $($R smembers host:room1:slots | sort | tr '\n' ' ')"

echo "## 4) 失败路径 1：r1 断开释放麦位后，排队的 r4 顶上"
$R srem host:room1:slots u1 >/dev/null
$R hset host:req:r1 state ended >/dev/null
echo "r4 再次同意 -> $($R --eval host.lua host:req:r4 host:room1:slots , u4 3)"
echo "麦位集合 -> $($R smembers host:room1:slots | sort | tr '\n' ' ')"

echo "## 5) 失败路径 2：对已结束的申请点同意"
echo "同意 r1（state=ended）-> $($R --eval host.lua host:req:r1 host:room1:slots , u1 3)"

echo "## 6) 可退开关：live:interact_mode on → off（关互动）→ on"
$R set live:interact_mode on >/dev/null
echo "当前模式 -> $($R get live:interact_mode)"
$R set live:interact_mode off >/dev/null
echo "回滚后模式 -> $($R get live:interact_mode)"