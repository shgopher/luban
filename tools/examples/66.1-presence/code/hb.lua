-- 心跳 + 聚合 + 变化检测，一步原子完成
-- KEYS[1]=pres:<uid>（ZSET，member=设备，score=过期时间 ms）
-- KEYS[2]=pres:state:<uid>（HASH：state / devices / ts）
-- ARGV[1]=设备 ARGV[2]=now_ms ARGV[3]=ttl_ms
local exp = tonumber(ARGV[2]) + tonumber(ARGV[3])
redis.call('ZADD', KEYS[1], exp, ARGV[1])
redis.call('ZREMRANGEBYSCORE', KEYS[1], 0, tonumber(ARGV[2]))
local n = redis.call('ZCARD', KEYS[1])
local state = 'offline'
if n > 0 then state = 'online' end
local prev = redis.call('HGET', KEYS[2], 'state')
redis.call('HSET', KEYS[2], 'state', state, 'devices', n, 'ts', ARGV[2])
if prev == state then
  return 'unchanged:' .. state .. ':' .. n
end
return 'changed:' .. state .. ':' .. n