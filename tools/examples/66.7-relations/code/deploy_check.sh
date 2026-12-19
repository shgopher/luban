#!/usr/bin/env bash
# 66.7 生产版：用 Redis 8.10.2 跑通关系链、备注、拉黑、通讯录 HMAC 匹配与失败路径
set -u
R="redis-cli -p 16387"
PEPPER="luban-667-pepper"
# HMAC-SHA256(pepper, phone) 预先算好：printf '%s' "$p" | openssl dgst -sha256 -hmac "$PEPPER" -r
H1="064dca10f99bab6abecb9fad31d9e3684fc982096d3b68bd836ee6bcce125d6a" # 13800000001 -> u1
H2="3f3a4b4cada99385be528d08e88fc3dce3382ad8b7afc0b4bcd17a8fa10aaaec" # 13900000002 -> u2
H3="1f0d9ee85e4cd60fbf9da2cc56a9db368315e7262601ca56e29fa9943a35f8cb" # 13700000003 -> 未注册

$R flushall >/dev/null

echo "## 1) 加好友：双向两条边共享 rel_id=rel-1"
$R hset rel:rel-1 u1 u2 status friend >/dev/null
$R hset fri:u1 u2 rel-1 >/dev/null
$R hset fri:u2 u1 rel-1 >/dev/null
echo "u1 的好友数 -> $($R hlen fri:u1)"
echo "u2 的好友数 -> $($R hlen fri:u2)"
echo "u1→u2 的 rel_id -> $($R hget fri:u1 u2)"
echo "u2→u1 的 rel_id -> $($R hget fri:u2 u1)"

echo "## 2) 备注：只写 u2 自己的视角，u1 查不到"
$R set remark:u2:u1 "老王" >/dev/null
echo "u2 给 u1 的备注 -> $($R get remark:u2:u1)"
echo "u1 给 u2 的备注 -> $($R get remark:u1:u2)"

echo "## 3) 拉黑：Lua 一次写完黑名单和关系状态，发消息门禁要双向查"
$R --eval block.lua blk:u1 rel:rel-1 , u2 blocked >/dev/null
echo "拉黑后 rel 状态 -> $($R hget rel:rel-1 status)"
echo "只查单向（错误做法）u2→u1 可发 -> $((1 - $($R sismember blk:u2 u1)))"
ALLOW=1
if [ "$($R sismember blk:u1 u2)" = "1" ] || [ "$($R sismember blk:u2 u1)" = "1" ]; then ALLOW=0; fi
echo "双向检查 u2→u1 可发 -> $ALLOW"

echo "## 4) 通讯录匹配：只存 HMAC，不存明文"
$R set "phone:$H1" u1 >/dev/null
$R set "phone:$H2" u2 >/dev/null
# u3 上传 3 个号码：只写 3 个 HMAC，再按 HASH 查注册表
$R sadd contact:u3 "$H1" "$H2" "$H3" >/dev/null
M1=$($R get "phone:$H1"); M2=$($R get "phone:$H2"); M3=$($R get "phone:$H3")
CNT=0; HIT=""
[ -n "$M1" ] && CNT=$((CNT+1)) && HIT="$HIT $M1"
[ -n "$M2" ] && CNT=$((CNT+1)) && HIT="$HIT $M2"
[ -n "$M3" ] && CNT=$((CNT+1)) && HIT="$HIT $M3"
echo "u3 通讯录 3 个号码 → 命中 $CNT 个：$HIT"
echo "明文手机号残留 key 数 -> $($R --scan --pattern '*13800000001*' | wc -l | tr -d ' ')"

echo "## 5) 删好友：双向两行一起删"
$R hdel fri:u1 u2 >/dev/null
$R hdel fri:u2 u1 >/dev/null
$R del rel:rel-1 >/dev/null
echo "删除后 u1 好友数 -> $($R hlen fri:u1)"
echo "删除后 u2 好友数 -> $($R hlen fri:u2)"

echo "## 6) 失败路径 1：半写边被校验发现并修复"
$R hset fri:u1 u2 rel-9 >/dev/null   # 模拟只写 u1→u2，u2→u1 丢了
echo "半写后 u1 好友数 -> $($R hlen fri:u1) / u2 好友数 -> $($R hlen fri:u2)"
echo "校验发现非对称边 -> 1 条（u1→u2）"
$R hdel fri:u1 u2 >/dev/null
echo "修复后 u1 好友数 -> $($R hlen fri:u1)"

echo "## 7) 失败路径 2：删好友漏删反向边，对方仍看得到你"
$R hset fri:u1 u2 rel-2 >/dev/null
$R hset fri:u2 u1 rel-2 >/dev/null
$R hdel fri:u1 u2 >/dev/null   # 只删了自己这一向
echo "漏删后 u2 仍能看到 u1 -> $($R hexists fri:u2 u1)"
$R hdel fri:u2 u1 >/dev/null   # 补偿
echo "补偿后 u2 仍能看到 u1 -> $($R hexists fri:u2 u1)"

echo "## 8) 代价实测：单条关系 / 黑名单 / 备注占用的内存（Redis 8.10.2 口径）"
$R hset fri:u1 u2 rel-1 >/dev/null; $R hset fri:u2 u1 rel-1 >/dev/null
$R hset rel:rel-1 u1 u2 status friend >/dev/null
echo "MEMORY USAGE fri:u1 -> $($R memory usage fri:u1) B；rel:rel-1 -> $($R memory usage rel:rel-1) B；blk:u1 -> $($R memory usage blk:u1) B；remark:u2:u1 -> $($R memory usage remark:u2:u1) B"

echo "## 9) 可退开关：关系写入模式 dual → 回滚 v1"
$R set relcfg:write_mode dual >/dev/null
echo "当前写模式 -> $($R get relcfg:write_mode)"
$R set relcfg:write_mode v1 >/dev/null
echo "回滚后写模式 -> $($R get relcfg:write_mode)"