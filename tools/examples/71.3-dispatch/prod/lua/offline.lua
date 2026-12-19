-- 骑手离线：下线标记 + 若名下有进行中订单则释放并回池重派
-- KEYS[1]=rider:online  KEYS[2]=rider:busy  KEYS[3]=order:owner  KEYS[4]=order:lock  KEYS[5]=dispatch:pending
-- ARGV[1]=riderId ARGV[2]=orderId（调用方传入其名下订单；无则传空串）
-- 返回：1=离线且有订单回池；0=离线但名下无该订单；-1=该骑手本来就不在线
if redis.call('EXISTS', KEYS[1]) == 0 then return -1 end
redis.call('DEL', KEYS[1])
if ARGV[2] == '' or redis.call('GET', KEYS[2]) ~= ARGV[2] then return 0 end
redis.call('DEL', KEYS[2])
redis.call('DEL', KEYS[3])
redis.call('DEL', KEYS[4])
redis.call('RPUSH', KEYS[5], ARGV[2])
redis.call('HINCRBY', 'dispatch:metrics', 'offline_reassign', 1)
return 1