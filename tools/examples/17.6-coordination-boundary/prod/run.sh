#!/usr/bin/env bash
# 远程专用演练：两个 Redis 7.4.1 容器模拟分区两侧，只写各自的 14 号库。
# 只创建/写入/停止/启动，不删除远程任何内容；SET 固定快照，重复运行不会把计数翻倍。
set -u
A()  { docker exec luban176-redis-a redis-cli -n 14 "$@"; }
B()  { docker exec luban176-redis-b redis-cli -n 14 "$@"; }
Ar() { docker exec luban176-redis-a redis-cli --raw -n 14 "$@"; }
Br() { docker exec luban176-redis-b redis-cli --raw -n 14 "$@"; }

echo '== 版本 =='
docker exec luban176-redis-a redis-server --version

echo
echo '== 分区两侧各自写入 =='
printf 'A SADD users:a u1 u2 u3 -> '; A SADD users:a u1 u2 u3
printf 'B SADD users:b u3 u4    -> '; B SADD users:b u3 u4
printf 'A SET amount:a 300       -> '; A SET amount:a 300
printf 'B SET amount:b 200       -> '; B SET amount:b 200
printf 'A SET balance:a 100      -> '; A SET balance:a 100
printf 'B SET balance:b 100      -> '; B SET balance:b 100
printf 'A SET draws:a 60         -> '; A SET draws:a 60
printf 'B SET draws:b 60         -> '; B SET draws:b 60

echo
echo '== 合并一：只增金额，直接相加 =='
MA=$(A GET amount:a); MB=$(B GET amount:b)
printf 'A GET amount:a -> %s ；B GET amount:b -> %s ；合计 %s\n' "$MA" "$MB" "$((MA+MB))"

echo
echo '== 合并二：去重人数，分别相加 vs 集合并 =='
AU=$(Ar SMEMBERS users:a | tr '\n' ' ')
BU=$(Br SMEMBERS users:b | tr '\n' ' ')
printf 'A SMEMBERS users:a -> %s\n' "$AU"
printf 'B SMEMBERS users:b -> %s\n' "$BU"
for u in $AU $BU; do A SADD users:merged "$u" >/dev/null; done
CA=$(A SCARD users:a); CB=$(B SCARD users:b); CM=$(A SCARD users:merged)
printf '分别计数 %s + %s = %s ；客户端集合并后 SCARD users:merged = %s\n' "$CA" "$CB" "$((CA+CB))" "$CM"

echo
echo '== 合并三：两边各自通过的取款，合起来破不变式 =='
BA=$(A GET balance:a); BB=$(B GET balance:b)
DA=$(A GET draws:a);   DB=$(B GET draws:b)
printf 'A 判 %s-%s=%s >= 0 ；B 判 %s-%s=%s >= 0\n' "$BA" "$DA" "$((BA-DA))" "$BB" "$DB" "$((BB-DB))"
printf '合并：%s-%s-%s=%s < 0\n' "$BA" "$DA" "$DB" "$((BA-DA-DB))"

echo
echo '== 合并四：两侧都注册 alice，单节点 NX 拦不住跨节点重复 =='
printf 'A SET alice:u1 1 NX -> '; A SET alice:u1 1 NX
printf 'B SET alice:u1 1 NX -> '; B SET alice:u1 1 NX
printf 'A GET alice:u1 -> '; A GET alice:u1
printf 'B GET alice:u1 -> '; B GET alice:u1
printf '同一节点第二次 NX（空行即 nil）-> '; A SET alice:u1 2 NX
printf 'A GET alice:u1 -> '; A GET alice:u1

echo
echo '== 失败路径 1：把集合当计数器 =='
printf 'A INCRBY users:a 1 -> '; A INCRBY users:a 1

echo
echo '== 失败路径 2：连错端口 =='
docker exec luban176-redis-a redis-cli -p 6390 PING 2>&1 | head -2

echo
echo '== 可退：停掉专用容器（不删除），再启动恢复 =='
docker stop luban176-redis-a luban176-redis-b
docker start luban176-redis-a luban176-redis-b
printf '恢复后 PING -> '; A PING
