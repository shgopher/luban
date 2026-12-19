#!/usr/bin/env bash
# 66.1 增补：Redis 8.10.2 跑通多设备 presence 聚合、去重广播、输入中节流与回退
set -u
cd "$(dirname "$0")"
R="redis-cli -p 16391"
$R flushall >/dev/null

T0=1700000000000   # 固定毫秒时间戳，结果可复算
TTL=30000

echo "## 1) 多设备心跳：phone/pad 在线，desktop 离线 → 聚合 online"
RES1=$($R --eval hb.lua pres:u1 pres:state:u1 , phone $T0 $TTL)
echo "第一次心跳 phone -> ${RES1}（状态变了 → changed，广播）"
echo "pad 心跳 -> $($R --eval hb.lua pres:u1 pres:state:u1 , pad $T0 $TTL)（状态没变，返回 unchanged，不广播）"
echo "聚合状态 -> $($R hget pres:state:u1 state)，在线设备 -> $($R hget pres:state:u1 devices)"

echo "## 2) 只有 pad 过期（把它的 score 改到过去）：聚合仍 online，不广播"
T1=$((T0 + 1000))
$R zadd pres:u1 $((T0 - 1)) pad >/dev/null
echo "手机续期 -> $($R --eval hb.lua pres:u1 pres:state:u1 , phone $T1 $TTL)"
echo "清理过期后在线设备 -> $($R zcount pres:u1 $T1 +inf)，聚合 -> $($R hget pres:state:u1 state)"

echo "## 3) 手机也过期：聚合 offline（ZSET 里还留着旧成员，ZCOUNT 过滤）"
T2=$((T0 + 600000))
echo "过期前 ZCARD -> $($R zcard pres:u1)"
$R zremrangebyscore pres:u1 0 $T2 >/dev/null
echo "清理后 ZCARD -> $($R zcard pres:u1)，ZCOUNT -> $($R zcount pres:u1 $T2 +inf)"
$R hset pres:state:u1 state offline >/dev/null
echo "聚合状态 -> $($R hget pres:state:u1 state)"

echo "## 4) 失败路径 1：只查单设备会误判离线"
T3=$((T0 + 600001))
$R zadd pres:u1 $((T3 + TTL)) desktop >/dev/null
echo "错误做法（只看 phone）-> $($R zscore pres:u1 phone)"
echo "正确做法（聚合所有未过期设备）-> $($R zcount pres:u1 $T3 +inf) 台在线"
$R del pres:u1 >/dev/null

echo "## 5) 输入中：旧信号 3s 节流 + 5s TTL"
echo "首次输入中（throttle NX）-> $($R set typing:thr:g1:u1 1 EX 3 NX)"
$R set typing:g1:u1 1 EX 5 >/dev/null
echo "1 秒内再次输入（throttle NX）-> $($R set typing:thr:g1:u1 1 EX 3 NX)（空=被节流，不广播）"
$R del typing:thr:g1:u1 >/dev/null
echo "节流窗口过后 -> $($R set typing:thr:g1:u1 1 EX 3 NX)"
echo "typing TTL -> $($R ttl typing:g1:u1)"
$R pexpire typing:g1:u1 300 >/dev/null
sleep 0.5
echo "300ms 后（模拟 TTL 到期）exists -> $($R exists typing:g1:u1)"

echo "## 6) 隐私开关与回退：presence:show_online 1 → 0（隐藏在线）→ 1"
$R set presence:show_online 1 >/dev/null
echo "展示在线 -> $($R get presence:show_online)"
$R set presence:show_online 0 >/dev/null
echo "隐藏在线（回滚） -> $($R get presence:show_online)"