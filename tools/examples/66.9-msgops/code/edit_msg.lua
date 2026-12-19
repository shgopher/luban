-- KEYS[1]=msg:<msg_id>；ARGV[1]=新正文，ARGV[2]=新版本号
-- 返回：-2 消息不存在；-1 已删除不可编辑；>0 编辑后的版本号
if redis.call('EXISTS', KEYS[1]) == 0 then
  return -2
end
if redis.call('HGET', KEYS[1], 'deleted') == '1' then
  return -1
end
redis.call('HSET', KEYS[1], 'text', ARGV[1], 'ver', ARGV[2])
return tonumber(ARGV[2])