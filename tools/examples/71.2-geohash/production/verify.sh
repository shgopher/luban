#!/bin/sh
# 71.2 生产版复验：Redis 8.10.2 in Docker（远程 Ubuntu）。只碰自己命名的容器/端口/键。
set -u
R="docker exec -i luban712-redis redis-cli"

echo "===== 0. 环境 ====="
docker exec luban712-redis redis-cli INFO server | grep -E "redis_version|os:|arch_bits|process_id"
uname -srm

echo
echo "===== 1. 灌 10 万点：GEOADD 用 (lon, lat)，不是 (lat, lon) ====="
awk 'BEGIN{
  srand(42);
  n=split("39.9042:116.4074,31.2304:121.4737,23.1291:113.2644,22.5431:114.0579,30.5728:104.0668,30.2741:120.1551,30.5928:114.3055,34.3416:108.9398,32.0603:118.7969,29.5630:106.5516,39.0842:117.2009,31.2989:120.5853,28.2282:112.9388,34.7466:113.6254,36.0671:120.3826,41.8057:123.4315,38.9140:121.6147,24.4798:118.0894,24.8801:102.8329,45.8038:126.5350",C,",");
  for(i=0;i<95000;i++){
    ci=(i%20)+1; split(C[ci],P,":");
    lat=P[1]+(rand()-0.5)*0.06; lng=P[2]+(rand()-0.5)*0.06;
    printf "GEOADD geo:live %.6f %.6f u%d\n", lng, lat, i;
  }
  for(i=95000;i<100000;i++){
    lat=18+rand()*36; lng=73+rand()*62;
    printf "GEOADD geo:live %.6f %.6f u%d\n", lng, lat, i;
  }
  printf "GEOADD geo:live 116.407400 39.904200 uBeijing\n";
}' > /root/luban712/geo-cmds.txt
wc -l < /root/luban712/geo-cmds.txt
$R FLUSHDB
docker exec -i luban712-redis redis-cli --pipe < /root/luban712/geo-cmds.txt
$R ZCARD geo:live
$R DBSIZE

echo
echo "----- 1.1 内存占用（每个 member 多少字节）-----"
$R MEMORY USAGE geo:live
$R INFO memory | grep -E "used_memory_human"

echo
echo "===== 2. GEOSEARCH：一条命令就是「半径圈选 + 距离排序」 ====="
$R GEOSEARCH geo:live FROMLONLAT 116.4074 39.9042 BYRADIUS 1 km ASC COUNT 5 WITHDIST WITHCOORD
echo "--- 半径 1 km 的总条数 ---"
$R GEOSEARCH geo:live FROMLONLAT 116.4074 39.9042 BYRADIUS 1 km | wc -l

echo
echo "===== 3. 坐标往返有损：GEOPOS 拿回来的不是存进去的那个数 ====="
grep -m1 " u0$" /root/luban712/geo-cmds.txt
$R GEOPOS geo:live u0
grep -m1 " uBeijing$" /root/luban712/geo-cmds.txt
$R GEOPOS geo:live uBeijing

echo
echo "===== 4. 纬度上限 ±85.05112878：超了直接报错，不是静默截断 ====="
$R GEOADD geo:live 116.4 91 u_bad_lat
$R GEOADD geo:live 200 39.9 u_bad_lng
$R ZSCORE geo:live u_bad_lat

echo
echo "===== 5. 跨 ±180° 经线：Redis GEO 自己要能跨线召回 ====="
$R GEOADD geo:warp 179.9950 -17.0000 w_east
$R GEOADD geo:warp -179.9950 -17.0000 w_west
$R GEOSEARCH geo:warp FROMLONLAT 179.9950 -17.0000 BYRADIUS 3 km ASC WITHDIST

echo
echo "===== 6. 失败路径 A：把 GEO 键当普通键用 / 把普通键当 GEO 用 ====="
$R SET str:key hello
$R GEOSEARCH str:key FROMLONLAT 116.4 39.9 BYRADIUS 1 km
$R ZADD z:plain 0 a 0 b 0 c
$R GEOSEARCH z:plain FROMLONLAT 116.4 39.9 BYRADIUS 1 km
echo "--- 参数写错（BYRADIUS 放在 FROMLONLAT 前）---"
$R GEOSEARCH geo:live BYRADIUS 1 km FROMLONLAT 116.4 39.9

echo
echo "===== 7. 失败路径 B：先加后删的中间态 = 同一会员落在两个格里 ====="
$R DEL c:old c:new dup:res
$R ZADD c:old 0 u1 0 u2
echo "--- 正确顺序：先 ZREM 旧格，再 ZADD 新格 ---"
$R ZREM c:old u1
$R ZADD c:new 0 u1
$R ZINTERSTORE dup:res 2 c:old c:new
$R ZCARD dup:res
echo "--- 错误顺序：先 ZADD 新格，再 ZREM 旧格（中间态被查询看到）---"
$R ZADD c:new 0 u2
$R ZINTERSTORE dup:res 2 c:old c:new
echo "重复候选数（此时旧格里 u2 还没删）:"; $R ZCARD dup:res
$R ZREM c:old u2
echo "--- 若在 ZREM 之前进程被杀，u2 永久留在两个格里 ---"

echo
echo "===== 8. 可退：影子重建 + RENAME 原子切换 + 回滚 ====="
sed 's/geo:live/geo:shadow/' /root/luban712/geo-cmds.txt > /root/luban712/geo-shadow.txt
docker exec -i luban712-redis redis-cli --pipe < /root/luban712/geo-shadow.txt
$R ZCARD geo:shadow
$R COPY geo:live geo:bak REPLACE
echo "--- 影子少一个点，切换后能看出来换的是哪一份 ---"
$R ZREM geo:shadow u0
$R ZSCORE geo:live u0
$R RENAME geo:shadow geo:live
$R ZSCORE geo:live u0
$R ZCARD geo:live
echo "--- 回滚：把坏的挪走，备份改回原名 ---"
$R RENAME geo:live geo:bad
$R RENAME geo:bak geo:live
$R ZSCORE geo:live u0
$R ZCARD geo:live
echo "--- 回滚失败路径：RENAME 一个不存在的键 ---"
$R RENAME geo:nope geo:live

echo
echo "===== 9. 大半径 = 全库扫描 ====="
$R GEOSEARCH geo:live FROMLONLAT 116.4074 39.9042 BYRADIUS 5000 km | wc -l

echo
echo "===== DONE ====="