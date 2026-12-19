-- 送礼幂等扣款 + 账本 + 榜单，一步原子完成
-- KEYS[1]=gift:order:<order_id> KEYS[2]=balance:<uid> KEYS[3]=rank:<room> KEYS[4]=ledger:<room>
-- ARGV[1]=order_id ARGV[2]=uid ARGV[3]=coins
-- 返回：1 扣款成功  0 同一单号的重试（幂等，不再扣）  -1 余额不足
local done = redis.call('HGET', KEYS[1], 'status')
if done == 'done' then
  return 0
end
local bal = tonumber(redis.call('GET', KEYS[2]) or '0')
local coins = tonumber(ARGV[3])
if bal < coins then
  return -1
end
redis.call('DECRBY', KEYS[2], coins)
redis.call('HSET', KEYS[1], 'status', 'done', 'uid', ARGV[2], 'coins', ARGV[3])
redis.call('ZINCRBY', KEYS[3], coins, ARGV[2])
redis.call('RPUSH', KEYS[4], ARGV[1] .. ':' .. ARGV[2] .. ':' .. ARGV[3])
return 1