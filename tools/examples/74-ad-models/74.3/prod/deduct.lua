-- KEYS[1] 预算余额（分）；KEYS[2] 已计费 click_id 集合
-- ARGV[1] 本次费用（分）；ARGV[2] click_id；ARGV[3] "1"=只判定不扣款
-- 返回 1 成功，0 预算不足，2 重复，3 dry-run 可扣，4 dry-run 会拒绝
local dry = ARGV[3] == "1"
if redis.call("SISMEMBER", KEYS[2], ARGV[2]) == 1 then
  if dry then return 4 else return 2 end
end
local left = tonumber(redis.call("GET", KEYS[1]) or "0")
local cost = tonumber(ARGV[1])
if left < cost then
  if dry then return 4 else return 0 end
end
if dry then return 3 end
redis.call("DECRBY", KEYS[1], cost)
redis.call("SADD", KEYS[2], ARGV[2])
return 1