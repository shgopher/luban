-- 一次原子完成：清窗口外账号 → 记本次账号 → 数窗口内账号 → 查账号上次指纹是否漂移 → 给出动作。
-- KEYS[1] = devfp:win:<指纹>（ZSET：member 是账号，score 是事件毫秒时间）
-- KEYS[2] = devfp:mode（observe / enforce；读不到时默认 observe，先观察再处置）
-- KEYS[3] = devfp:lastfp:<账号>（这个账号上一次用的指纹，用来发现改机后的指纹漂移）
-- ARGV[1] = 当前毫秒时间  ARGV[2] = 账号  ARGV[3] = 窗口毫秒  ARGV[4] = 账号数阈值  ARGV[5] = 本次指纹名
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[3])
local limit = tonumber(ARGV[4])
local fp = ARGV[5]

local mode = redis.call('GET', KEYS[2]) or 'observe'
local drift = 'none'
local last = redis.call('GET', KEYS[3])
if last and last ~= fp then
  drift = last .. '->' .. fp
end
redis.call('SET', KEYS[3], fp, 'EX', 86400)

redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - window)
redis.call('ZADD', KEYS[1], now, ARGV[2])
redis.call('EXPIRE', KEYS[1], math.ceil(window / 1000) + 60)

local n = redis.call('ZCARD', KEYS[1])
local accounts = redis.call('ZRANGE', KEYS[1], 0, -1)
local action = 'pass'
if n > limit then
  if mode == 'enforce' then action = 'gray' else action = 'would_gray' end
end
return string.format('action=%s n=%d accounts=[%s] drift=%s',
  action, n, table.concat(accounts, ','), drift)