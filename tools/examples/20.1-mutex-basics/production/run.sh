#!/usr/bin/env bash
# 20.1 生产版：真实 Redis 7.4.1 的集中式互斥 + fencing token。
# 演示：SET NX 抢锁 → 租约到期后新持有者拿更高 token → Lua 原子校验拒绝旧持有者。
# 用法：bash run.sh [redis-cli 命令前缀]
#   本机：bash run.sh                          （连 127.0.0.1:6381 的自有实例）
#   远程：bash run.sh "docker exec luban201-redis redis-cli"
set -u

# RC 是 redis-cli 前缀：本机直接 redis-cli -p 6381，远程走 docker exec。
if [ "$#" -ge 1 ] && [ -n "$1" ]; then
  RC_PREFIX="$1"
else
  RC_PREFIX="redis-cli -p 6381"
fi
rc() { ${RC_PREFIX} "$@"; }

echo "=== 环境：Redis 版本 ==="
rc INFO server | grep -E 'redis_version|os:' | tr -d '\r'

echo
echo "=== 前置：清掉本轮自有键（只删 luban201: 前缀，不碰既有数据）==="
rc DEL luban201:lock luban201:token luban201:fence luban201:resource >/dev/null

echo
echo "=== 场景1：客户端 A 抢锁并写入，拿到 token=1 ==="
echo "-- SET NX PX 30000（键不存在才成功，30 秒租约）"
rc SET luban201:lock A NX PX 30000
echo "-- INCR 拿到单调递增令牌"
rc INCR luban201:token
echo "-- Lua 原子写：令牌 > 已见最大值才写（首次，最大=0，token=1 通过）"
rc EVAL "local seen=tonumber(redis.call('GET',KEYS[2]) or '0'); local t=tonumber(ARGV[1]); if t > seen then redis.call('SET',KEYS[1],ARGV[2]); redis.call('SET',KEYS[2],ARGV[1]); return 'ACCEPT' else return 'REJECT' end" 2 luban201:resource luban201:fence 1 A
echo "-- 读回临界资源："
rc GET luban201:resource

echo
echo "=== 场景2：A 的租约到期（GC 停顿 12s > 30s 租约的模拟用 DEL 直接到期）==="
echo "-- 实际应用里靠 PX 自动过期；这里用 DEL 模拟『持有者已暂停、锁已释放』"
rc DEL luban201:lock
echo "-- 客户端 B 抢锁成功，拿到 token=2"
rc SET luban201:lock B NX PX 30000
rc INCR luban201:token
echo "-- B 写入：token=2 > 已见最大=1，通过"
rc EVAL "local seen=tonumber(redis.call('GET',KEYS[2]) or '0'); local t=tonumber(ARGV[1]); if t > seen then redis.call('SET',KEYS[1],ARGV[2]); redis.call('SET',KEYS[2],ARGV[1]); return 'ACCEPT' else return 'REJECT' end" 2 luban201:resource luban201:fence 2 B
rc GET luban201:resource

echo
echo "=== 场景3：A 从停顿中恢复，仍以为自己持有锁，用旧 token=1 写 ==="
echo "-- A 检查锁：已是 B 的名字（但 A 的本地缓存还以为持锁）"
rc GET luban201:lock
echo "-- A 直接写共享资源，不带 fencing → 双写发生（这是没有 fencing 的世界）"
rc SET luban201:resource A-STALE-WRITE
echo "-- 读到被污染的值："
rc GET luban201:resource
echo "-- 恢复正确值 B（重放 B 的令牌）"
rc SET luban201:resource B
echo "-- 现在加 fencing：A 用旧 token=1 写，存储层已见最大=2 → 拒绝"
rc EVAL "local seen=tonumber(redis.call('GET',KEYS[2]) or '0'); local t=tonumber(ARGV[1]); if t > seen then redis.call('SET',KEYS[1],ARGV[2]); redis.call('SET',KEYS[2],ARGV[1]); return 'ACCEPT' else return 'REJECT' end" 2 luban201:resource luban201:fence 1 A-STALE-WRITE
echo "-- 资源未被污染："
rc GET luban201:resource

echo
echo "=== 场景4：失败路径 ==="
echo "-- 4a 锁已存在时再抢：SET NX 返回 nil（抢锁失败，符合预期）"
rc SET luban201:lock C NX PX 30000
echo "-- 4b 不带 fencing 的裸写永远返回 OK，Redis 无法分辨新旧持有者（这就是必须 fencing 的原因）"
rc SET luban201:resource C-NO-FENCING
rc SET luban201:resource B
echo "-- 4c key 过期后 GET 返回空（租约释放的证据）"
rc DEL luban201:lock
rc GET luban201:lock
echo "-- 4d 过期后再抢：SET NX 成功"
rc SET luban201:lock C NX PX 30000

echo
echo "=== 可退：删掉本轮自有键，确认集群仍在 ==="
rc DEL luban201:lock luban201:token luban201:fence luban201:resource
rc PING
