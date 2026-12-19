-- KEYS[1]=blk:<blocker>，KEYS[2]=rel:<rel_id>
-- ARGV[1]=被拉黑者，ARGV[2]=关系新状态
redis.call('SADD', KEYS[1], ARGV[1])
redis.call('HSET', KEYS[2], 'status', ARGV[2])
return 1