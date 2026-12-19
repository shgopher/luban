-- KEYS[1] = 库存 key，KEYS[2] = 用户在本次活动里的限购计数 key
-- ARGV[1] = 本次买几件，ARGV[2] = 每人限购几件，ARGV[3] = 限购计数过期秒数
local qty = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
local bought = tonumber(redis.call('GET', KEYS[2]) or '0')
if bought + qty > limit then
  return -2
end
local left = tonumber(redis.call('GET', KEYS[1]) or '-1')
if left < qty then
  return -1
end
redis.call('INCRBY', KEYS[2], qty)
if redis.call('TTL', KEYS[2]) < 0 then
  redis.call('EXPIRE', KEYS[2], ARGV[3])
end
return redis.call('DECRBY', KEYS[1], qty)