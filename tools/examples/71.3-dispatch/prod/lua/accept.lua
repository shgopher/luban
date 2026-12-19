-- 骑手确认接单：清掉待接单锁，owner 从 pending 改成 accepted
-- KEYS[1]=order:owner  KEYS[2]=order:lock  KEYS[3]=rider:busy
-- ARGV[1]=riderId
-- 返回：1=接单成功；0=不是当前分配对象/订单已释放；-1=重复接单
local v = redis.call('GET', KEYS[1])
local pending = ARGV[1] .. ':pending'
local accepted = ARGV[1] .. ':accepted'
if v == accepted then return -1 end
if v ~= pending then return 0 end
redis.call('DEL', KEYS[2])
redis.call('SET', KEYS[1], accepted)
redis.call('HINCRBY', 'dispatch:metrics', 'accept_ok', 1)
return 1