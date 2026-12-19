-- KEYS[1]=分片哈希 upload:<uid>:<upload_id>:parts
-- ARGV[1]=分片号  ARGV[2]=该片 sha256
-- 返回：1=新写入  0=同 sha 重复上传（幂等）  -1=同片不同 sha（冲突，拒收）
local cur = redis.call('HGET', KEYS[1], ARGV[1])
if not cur then
  redis.call('HSET', KEYS[1], ARGV[1], ARGV[2])
  return 1
end
if cur == ARGV[2] then
  return 0
end
return -1