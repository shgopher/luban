-- KEYS[1] = 一次性令牌 key；返回 1 表示本次核销成功，0 表示已被用过或不存在
if redis.call('EXISTS', KEYS[1]) == 0 then
  return 0
end
redis.call('DEL', KEYS[1])
return 1