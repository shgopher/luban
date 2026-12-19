-- 滑动窗口限流：KEYS[1]=rl:<sender>，ARGV[1]=now_ms ARGV[2]=window_ms ARGV[3]=limit ARGV[4]=member
-- 返回：>0 当前窗口内第几条放行；-1 超限，拒绝
local now = tonumber(ARGV[1])
local win = tonumber(ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], 0, now - win)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[3]) then
  return -1
end
redis.call('ZADD', KEYS[1], now, ARGV[4])
redis.call('EXPIRE', KEYS[1], 120)
return redis.call('ZCARD', KEYS[1])