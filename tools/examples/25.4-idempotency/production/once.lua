-- 把「读 + 标记消费」合成 Redis 内的一次原子操作。
-- ok       = 第一次
-- replay   = 同一个令牌再来
-- missing  = 从未签发或已过期
local v = redis.call('GET', KEYS[1])
if v == false then return 'missing' end
if v == 'consumed' then return 'replay' end
redis.call('SET', KEYS[1], 'consumed', 'KEEPTTL')
return 'ok'
