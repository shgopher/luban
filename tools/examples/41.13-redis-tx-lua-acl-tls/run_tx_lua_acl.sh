#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker exec redis41 redis-cli ACL SETUSER default on '>adminpass' >/dev/null
R() { docker exec -i -e REDISCLI_AUTH=adminpass redis41 redis-cli --user default --no-auth-warning "$@"; }
echo "=== 1) MULTI / EXEC：命令排队后按顺序执行，但不支持回滚 ==="
R SET tx:k 1 >/dev/null
echo "--- MULTI 后 INCR 两次（QUEUED，EXEC 返回两项结果）---"
printf 'MULTI\nINCR tx:k\nINCR tx:k\nEXEC\n' | R | cat -v
echo "--- MULTI 入队后 DISCARD 取消 ---"
printf 'MULTI\nSET tx:cancel yes\nDISCARD\nEXISTS tx:cancel\n' | R | cat -v
echo "--- 运行时错误：SET 成功、INCR 对非整数报错、后面的 SET 仍执行（不回滚）---"
printf 'MULTI\nSET tx:err hello\nINCR tx:err\nSET tx:after yes\nEXEC\nGET tx:after\n' | R | cat -v
echo
echo "=== 2) WATCH + MULTI：被其他客户端改动则 EXEC 返回 nil（乐观锁） ==="
R SET balance 100 >/dev/null
echo "--- A 先 WATCH balance，B 在 EXEC 前把 balance 改成 999 ---"
{ printf 'WATCH balance\n'; sleep 1; printf 'MULTI\nINCR balance\nEXEC\n'; } | docker exec -i -e REDISCLI_AUTH=adminpass redis41 redis-cli --user default --no-auth-warning > /tmp/redis_watch_a.txt &
PA=$!
sleep 0.4
echo "B SET balance 999 -> $(R SET balance 999)"
wait $PA
echo "A WATCH 会话输出（WATCH=OK，MULTI=OK，INCR=QUEUED，EXEC 空行=nil）："; cat -v /tmp/redis_watch_a.txt
echo "最终 balance=$(R GET balance)（A 的 INCR 未生效）"
echo
echo "=== 3) Lua EVAL：单线程内原子执行，用于幂等/比较后扣减 ==="
R DEL idem:req1 >/dev/null
echo "--- 第一次带请求 id 执行 ---"
R EVAL "local v = redis.call('GET', KEYS[1]); if v then return 'EXISTING:' .. v end; redis.call('SET', KEYS[1], ARGV[1], 'EX', 60); return 'CREATED:' .. ARGV[1]" 1 idem:req1 req1-value
echo "--- 同一个 id 重放（不同参数）：返回已有值，不覆盖 ---"
R EVAL "local v = redis.call('GET', KEYS[1]); if v then return 'EXISTING:' .. v end; redis.call('SET', KEYS[1], ARGV[1], 'EX', 60); return 'CREATED:' .. ARGV[1]" 1 idem:req1 other-value
echo "--- 秒杀式比较并扣减：库存 10，连续扣 3、扣 2 ---"
R SET stock 10 >/dev/null
CAS="local s = tonumber(redis.call('GET', KEYS[1])); if not s or s < tonumber(ARGV[1]) then return -1 end; return redis.call('DECRBY', KEYS[1], ARGV[1])"
echo -n "EVAL 扣 3 -> "; R EVAL "$CAS" 1 stock 3
echo -n "EVAL 扣 2 -> "; R EVAL "$CAS" 1 stock 2
echo "stock=$(R GET stock)"
echo "--- SCRIPT LOAD + EVALSHA 复用脚本缓存 ---"
SHA=$(R SCRIPT LOAD "return redis.call('GET', KEYS[1])")
echo "sha=${SHA:0:12}..."; echo -n "EVALSHA stock -> "; R EVALSHA "$SHA" 1 stock
echo
echo "=== 4) ACL：按用户限制命令与 key 前缀 ==="
R SET cache:user:1 alice >/dev/null; R SET secret:pay:1 999 >/dev/null
R ACL SETUSER app on '>apppass' '~cache:*' '+acl|whoami' +get +set -del >/dev/null
APP() { docker exec -e REDISCLI_AUTH=apppass redis41 redis-cli --user app --no-auth-warning "$@"; }
echo -n "app ACL WHOAMI -> "; APP ACL WHOAMI
echo -n "app GET cache:user:1 -> "; APP GET cache:user:1
echo -n "app SET cache:user:2 -> "; APP SET cache:user:2 bob
echo -n "app GET secret:pay:1 -> "; APP GET secret:pay:1 2>&1 || true
echo -n "app DEL cache:user:1 -> "; APP DEL cache:user:1 2>&1 || true
echo -n "错误密码 AUTH -> "; docker exec -e REDISCLI_AUTH=wrong redis41 redis-cli --user app --no-auth-warning GET cache:user:1 2>&1 || true
echo -n "未认证默认用户 -> "; docker exec redis41 redis-cli GET cache:user:1 2>&1 || true
echo "--- ACL LIST app 规则 ---"; R ACL LIST | grep '^user app' || true
echo "--- ACL GETUSER app ---"; R ACL GETUSER app
