-- 接单超时回收：lock 过期且 owner 仍是 pending → 释放骑手占用、订单回池、记重派指标
-- KEYS[1]=order:owner  KEYS[2]=order:lock  KEYS[3]=rider:busy  KEYS[4]=dispatch:pending
-- ARGV[1]=riderId ARGV[2]=orderId
-- 返回：1=已回收；0=状态不符（已接单/已释放）；-1=锁还在，未超时
local v = redis.call('GET', KEYS[1])
if v ~= ARGV[1] .. ':pending' then return 0 end
if redis.call('EXISTS', KEYS[2]) == 1 then return -1 end
redis.call('DEL', KEYS[1])
redis.call('DEL', KEYS[3])
redis.call('RPUSH', KEYS[4], ARGV[2])
redis.call('HINCRBY', 'dispatch:metrics', 'timeout_reassign', 1)
return 1