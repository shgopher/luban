#!/usr/bin/env bash
# 66.10 生产版：Redis 8.10.2 跑审核队列、滑动窗口反垃圾、举报工单、哈希链审计与留存
# 在宿主机执行（需要本机有 redis-cli 与 openssl）
set -u
cd "$(dirname "$0")"
R="redis-cli -p 16390"
$R flushall >/dev/null

echo "## 1) 审核队列：Redis Stream 收消息，消费组读一条并 ACK"
$R xadd mod:queue '*' id m2 from u2 verdict review >/dev/null
$R xadd mod:queue '*' id m3 from u2 verdict review >/dev/null
$R xgroup create mod:queue modgroup 0 >/dev/null
$R xreadgroup group modgroup c1 count 1 streams mod:queue '>' >/dev/null
echo "xlen -> $($R xlen mod:queue)；pending -> $($R xpending mod:queue modgroup | head -1)"

echo "## 2) 滑动窗口反垃圾：u2 在 60s 窗口内发同文，阈值 2（第 3 条被拒）"
NOW=1000000
for i in 1 2 3; do
  echo "第 $i 条 -> $($R --eval ratelimit.lua rl:u2 , $NOW 60000 2 m$i)"
done
$R set block:u2 1 ex 86400 >/dev/null
echo "封禁开关 block:u2 -> $($R get block:u2)，ttl -> $($R ttl block:u2)"

echo "## 3) 举报工单状态机：open → reviewed → acted → appeal=upheld"
$R hset report:r1 msg m2 reporter u3 status open >/dev/null
$R hset report:r1 status reviewed >/dev/null
$R hset report:r1 action "delete+mute24h" >/dev/null
$R hset report:r1 appeal upheld >/dev/null
echo "工单 -> $($R hget report:r1 status) action=$($R hget report:r1 action) appeal=$($R hget report:r1 appeal)"

echo "## 4) 合规证据链：3 条记录哈希串联，与原理版 h1/h2/h3 同源"
prev=genesis
i=0
for body in "m1|ingest|pass" "m2|review|keyword_hit" "m2|report|action=delete+mute24h"; do
  i=$((i+1))
  cur=$(printf '%s|%s' "$prev" "$body" | openssl dgst -sha256 -r | cut -d' ' -f1)
  $R hset audit:events "$i" "$body|$cur" >/dev/null
  echo "h$i=${cur:0:12}"
  prev=$cur
done

echo "## 5) 篡改检测：改第 2 条记录后重算，在 index=2 断裂"
prev=genesis
bad=0
for j in 1 2 3; do
  rec=$($R hget audit:events "$j")
  body=${rec%|*}
  if [ "$j" = "2" ]; then body="m2|review|pass"; fi
  cur=$(printf '%s|%s' "$prev" "$body" | openssl dgst -sha256 -r | cut -d' ' -f1)
  stored=${rec##*|}
  if [ "$cur" != "$stored" ]; then bad=$j; break; fi
  prev=$stored
done
echo "校验结果 -> 在第 $bad 条发现不一致"

echo "## 6) 留存与 legal hold：默认 180 天（15552000s），hold 不设过期"
$R setex archive:m1 15552000 "m1" >/dev/null
$R set archive:m2 "m2" >/dev/null
$R sadd legal_hold m2 >/dev/null
echo "archive:m1 ttl -> $($R ttl archive:m1)（>0 表示会过期）"
echo "archive:m2 ttl -> $($R ttl archive:m2)（-1 表示永不过期，legal_hold=$($R sismember legal_hold m2)）"

echo "## 6b) 存储代价：留存记录与审计链键的内存（Redis 8.10.2，MEMORY USAGE 口径）"
echo "MEMORY USAGE archive:m1 -> $($R memory usage archive:m1) B；audit:events -> $($R memory usage audit:events) B；rl:u2 -> $($R memory usage rl:u2) B"

echo "## 7) E2EE 边界：密文消息跳过明文扫描，只写元数据与举报入口"
$R hset msg:m5 e2ee 1 ciphertext "6f1d...ciphertext..." >/dev/null
SCAN=$($R hget msg:m5 e2ee)
if [ "$SCAN" = "1" ]; then echo "m5 e2ee=1 → 明文扫描=跳过，入队原因=用户举报(u3)"; fi

echo "## 8) 失败路径 1：消费者读了一条但没 ACK（崩溃）→ pending 留在队列里"
echo "未 ACK 前 pending -> $($R xpending mod:queue modgroup | head -1)"
$R xreadgroup group modgroup c2 count 1 streams mod:queue 0 >/dev/null
$R xack mod:queue modgroup "$($R xrange mod:queue - + | head -1)" >/dev/null 2>&1
echo "认领并 ACK 后 pending -> $($R xpending mod:queue modgroup | head -1)"

echo "## 9) 失败路径 2：审核不可用时 shadow / enforce 两档"
$R set mod:mode shadow >/dev/null
echo "shadow 模式：消息放行但记录（delivered+recorded）"
$R set mod:mode enforce >/dev/null
echo "enforce 模式：命中规则直接拒收（reject）"

echo "## 10) 可退开关：mod:mode enforce → shadow（先影子跑，再放量）"
echo "当前模式 -> $($R get mod:mode)"
$R set mod:mode shadow >/dev/null
echo "回滚后模式 -> $($R get mod:mode)"