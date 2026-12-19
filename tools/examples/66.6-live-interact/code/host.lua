-- 连麦麦位：KEYS[1]=host:req:<req_id> KEYS[2]=host:<room>:slots
-- ARGV[1]=uid ARGV[2]=max_slots
-- 返回：1 同意成功  0 重复同意（幂等忽略）  -1 麦位已满（排队）  -2 申请不存在或状态不允许
local st = redis.call('HGET', KEYS[1], 'state')
if st == 'accepted' then
  return 0
end
if st ~= 'pending' then
  return -2
end
if redis.call('SCARD', KEYS[2]) >= tonumber(ARGV[2]) then
  return -1
end
redis.call('SADD', KEYS[2], ARGV[1])
redis.call('HSET', KEYS[1], 'state', 'accepted')
return 1