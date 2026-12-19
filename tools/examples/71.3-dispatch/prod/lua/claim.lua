-- 71.3 增补：原子占位（抢单/派单）
-- KEYS[1]=dispatch:paused  KEYS[2]=order:lock  KEYS[3]=order:owner  KEYS[4]=rider:busy  KEYS[5]=rider:online  KEYS[6]=dispatch:pending
-- ARGV[1]=orderId ARGV[2]=riderId ARGV[3]=ttlMs
-- 返回：1=占位成功；-1=订单已被占/已派；-2=调度暂停；-3=骑手正在服务其他订单；-4=骑手离线
if redis.call('EXISTS', KEYS[1]) == 1 then return -2 end
if redis.call('EXISTS', KEYS[2]) == 1 or redis.call('EXISTS', KEYS[3]) == 1 then return -1 end
if redis.call('EXISTS', KEYS[4]) == 1 then return -3 end
if redis.call('EXISTS', KEYS[5]) == 0 then return -4 end
redis.call('SET', KEYS[2], ARGV[2], 'PX', tonumber(ARGV[3]))
redis.call('SET', KEYS[3], ARGV[2] .. ':pending')
redis.call('SET', KEYS[4], ARGV[1])
redis.call('LREM', KEYS[6], 0, ARGV[1])
redis.call('HINCRBY', 'dispatch:metrics', 'claim_ok', 1)
return 1