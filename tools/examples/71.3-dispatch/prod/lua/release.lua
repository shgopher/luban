-- 回滚/撤销：把已接单订单从骑手名下释放（用于事故回退、人工改派）
-- KEYS[1]=order:owner  KEYS[2]=order:lock  KEYS[3]=rider:busy
-- ARGV[1]=riderId
-- 返回：1=已释放；0=该骑手并未接这一单
local accepted = ARGV[1] .. ':accepted'
if redis.call('GET', KEYS[1]) ~= accepted then return 0 end
redis.call('DEL', KEYS[1])
redis.call('DEL', KEYS[2])
redis.call('DEL', KEYS[3])
redis.call('HINCRBY', 'dispatch:metrics', 'rollback', 1)
return 1