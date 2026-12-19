#!/bin/sh
# 71.2 生产版复验（第二组）：把每条命令和它的回显一起打出来，方便正文直接引用。
set -u
R="docker exec -i luban712-redis redis-cli"
run() { echo "\$ redis-cli $*"; $R "$@" 2>&1; echo; }

echo "===== A. 52 位分数：GEO 键底层就是一个 ZSET ====="
run ZRANGE geo:live 0 1 WITHSCORES
run ZSCORE geo:live uBeijing
echo "GC 后每个 member 的字节数：7,756,275 / 100,001 = $(awk 'BEGIN{printf "%.1f", 7756275/100001}') B"

echo "===== B. 参数错误：缺 BY* 家族 ====="
run GEOSEARCH geo:live FROMLONLAT 116.4 39.9
echo "===== C. 参数错误：半径不是数字 ====="
run GEOSEARCH geo:live FROMLONLAT 116.4 39.9 BYRADIUS abc km

echo "===== D. 把 (lat,lng) 写成 (lng,lat)：经纬度顺序反了会怎样 ====="
run GEOADD geo:swapped 39.9042 116.4074 beijing
run GEOADD geo:swapped 31.2304 121.4737 shanghai

echo "===== E. 普通 ZSET 当 GEO 用：静默返回空，比报错更危险 ====="
run DEL z:plain
run ZADD z:plain 0 a 100 0 b 200 0 c 300
run ZRANGE z:plain 0 -1 WITHSCORES
run GEOSEARCH z:plain FROMLONLAT 116.4 39.9 BYRADIUS 1 km
echo "（上面这个空结果不代表本地没有数据，只代表分数不是 geohash）"

echo "===== F. 先加后删 / 先删后加：中间态有没有重复候选 ====="
run DEL c:old c:new dup
run ZADD c:old 0 u1 0 u2
echo "-- 正确顺序：先把 u1 从旧格删掉，再加进新格 --"
run ZREM c:old u1
run ZADD c:new 0 u1
run ZINTERSTORE dup 2 c:old c:new
run ZCARD dup
echo "-- 错误顺序：先把 u2 加进新格，再删旧格；查询正好落在中间态 --"
run ZADD c:new 0 u2
run ZINTERSTORE dup 2 c:old c:new
run ZCARD dup
echo "-- 若进程在 ZREM 前被杀，u2 就永久留在两个格里 --"
run ZSCORE c:old u2
run ZSCORE c:new u2

echo "===== G. 影子切换与回滚（带标签）====="
run DEL geo:shadow geo:bak geo:bad
run ZCARD geo:live
echo "\$ redis-cli --pipe < geo-shadow.txt"
docker exec -i luban712-redis redis-cli --pipe < /root/luban712/geo-shadow.txt
run ZCARD geo:shadow
run ZREM geo:shadow u0
echo "-- 切换前：live 里有 u0，shadow 里没有 --"
run ZSCORE geo:live u0
run ZSCORE geo:shadow u0
run RENAME geo:shadow geo:live
echo "-- 切换后：u0 消失、总数少 1，说明换成影子的那一份 --"
run ZSCORE geo:live u0
run ZCARD geo:live
echo "-- 回滚：先把新键挪开，再把备份改回原名 --"
run COPY geo:bad geo:keep REPLACE
run RENAME geo:live geo:bad2
run ZCARD geo:bad2
run RENAME geo:nope geo:live

echo "===== DONE ====="