-- 弹幕滑动窗口限流：KEYS[1]=danmaku:<room>
-- ARGV[1]=now_ms ARGV[2]=window_ms ARGV[3]=limit ARGV[4]=本次涌入条数
-- 返回：{涌入, 放行, 丢弃, 窗口内当前条数}
local now = tonumber(ARGV[1])
local win = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local inN = tonumber(ARGV[4])
redis.call('ZREMRANGEBYSCORE', KEYS[1], 0, now - win)
local added = 0
for i = 1, inN do
  if redis.call('ZCARD', KEYS[1]) < limit then
    redis.call('ZADD', KEYS[1], now, 'm' .. i)
    added = added + 1
  end
end
return {inN, added, inN - added, redis.call('ZCARD', KEYS[1])}