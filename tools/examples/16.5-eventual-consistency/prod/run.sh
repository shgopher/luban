#!/usr/bin/env bash
# 16.5 生产版：两个真 Redis 7.4.1 实例，演示「分区写 → 反熵合并 → 收敛但可能错 → 可退」。
# 只用 docker exec redis-cli；两端容器名用 CA/CB 环境变量指定，脚本不删除任何数据。
set -u
CA=${CA:-luban165-redis-a}
CB=${CB:-luban165-redis-b}
RI() { docker exec "$1" redis-cli "${@:2}"; }

MERGE_GC='local s=KEYS[1]; local d=KEYS[2]; local dry=ARGV[1]; local n=0; for _,f in ipairs({"a","b"}) do local v=tonumber(redis.call("HGET",s,f) or "0"); local c=tonumber(redis.call("HGET",d,f) or "0"); if v>c then n=n+1; if dry~="dry" then redis.call("HSET",d,f,v) end end end; return n'
LWW='local vk=KEYS[1]; local tk=KEYS[2]; local v=ARGV[1]; local ts=tonumber(ARGV[2]); local dry=ARGV[3]; local old=tonumber(redis.call("GET",tk) or "0"); if ts>old then if dry~="dry" then redis.call("SET",vk,v); redis.call("SET",tk,ts) end; return "update" end; return "keep"'

echo "== 0 版本与拓扑 =="
for c in "$CA" "$CB"; do printf '%s ' "$c"; RI "$c" INFO server | grep redis_version | tr -d '\r'; done

echo "== 1 分区期间各自写 =="
RI "$CA" HSET l165:gc:a a 3 b 0 >/dev/null
RI "$CB" HSET l165:gc:b a 0 b 2 >/dev/null
echo "A/B 各写入两个计数分量（值在第 2 步读出）"
echo -n "A SET reg="; RI "$CA" SET l165:reg A:第3次写
echo -n "A SET ts="; RI "$CA" SET l165:reg:ts 203
echo -n "B SET reg="; RI "$CB" SET l165:reg B:第5次写
echo -n "B SET ts="; RI "$CB" SET l165:reg:ts 105

echo "== 2 分区期间读：两边不同 =="
A1=$(RI "$CA" HGET l165:gc:a a); A2=$(RI "$CA" HGET l165:gc:a b)
B1=$(RI "$CB" HGET l165:gc:b a); B2=$(RI "$CB" HGET l165:gc:b b)
echo "A gc=$A1/$A2 sum=$((A1 + A2)) reg=$(RI "$CA" GET l165:reg) ts=$(RI "$CA" GET l165:reg:ts)"
echo "B gc=$B1/$B2 sum=$((B1 + B2)) reg=$(RI "$CB" GET l165:reg) ts=$(RI "$CB" GET l165:reg:ts)"

echo "== 3 反熵送来对方版本（只写暂存键，不改正式值） =="
RI "$CA" HSET l165:stage:b a 0 b 2 >/dev/null
RI "$CB" HSET l165:stage:a a 3 b 0 >/dev/null
echo "A stage=$(RI "$CA" HMGET l165:stage:b a b | tr '\n' '/' | sed 's:/$::')"
echo "B stage=$(RI "$CB" HMGET l165:stage:a a b | tr '\n' '/' | sed 's:/$::')"

echo "== 4 dry-run：只报要改几个分量 =="
echo -n "A dry="; RI "$CA" EVAL "$MERGE_GC" 2 l165:stage:b l165:gc:a dry
echo -n "B dry="; RI "$CB" EVAL "$MERGE_GC" 2 l165:stage:a l165:gc:b dry

echo "== 5 正式合并：G-Counter 逐分量取 max =="
echo -n "A apply="; RI "$CA" EVAL "$MERGE_GC" 2 l165:stage:b l165:gc:a apply
echo -n "B apply="; RI "$CB" EVAL "$MERGE_GC" 2 l165:stage:a l165:gc:b apply
A1=$(RI "$CA" HGET l165:gc:a a); A2=$(RI "$CA" HGET l165:gc:a b)
B1=$(RI "$CB" HGET l165:gc:b a); B2=$(RI "$CB" HGET l165:gc:b b)
echo "A gc=$A1/$A2 sum=$((A1 + A2))"
echo "B gc=$B1/$B2 sum=$((B1 + B2))"

echo "== 6 重复合并：返回 0，不再加一次 =="
echo -n "A again="; RI "$CA" EVAL "$MERGE_GC" 2 l165:stage:b l165:gc:a apply
echo -n "B again="; RI "$CB" EVAL "$MERGE_GC" 2 l165:stage:a l165:gc:b apply

echo "== 7 LWW：同一批数据，收敛到旧值 =="
echo -n "A lww dry="; RI "$CA" EVAL "$LWW" 2 l165:reg l165:reg:ts "B:第5次写" 105 dry
echo -n "B lww dry="; RI "$CB" EVAL "$LWW" 2 l165:reg l165:reg:ts "A:第3次写" 203 dry
echo -n "A lww apply="; RI "$CA" EVAL "$LWW" 2 l165:reg l165:reg:ts "B:第5次写" 105 apply
echo -n "B lww apply="; RI "$CB" EVAL "$LWW" 2 l165:reg l165:reg:ts "A:第3次写" 203 apply
echo "A now=$(RI "$CA" GET l165:reg) ts=$(RI "$CA" GET l165:reg:ts)"
echo "B now=$(RI "$CB" GET l165:reg) ts=$(RI "$CB" GET l165:reg:ts)"

echo "== 8 三条失败路径 =="
RI "$CA" SET l165:bad plain >/dev/null
echo -n "WRONGTYPE: "; RI "$CA" HGET l165:bad a 2>&1 || true
echo -n "Lua bad arg: "; RI "$CA" EVAL 'return tonumber(ARGV[1]) + 1' 0 abc 2>&1 || true
echo -n "拒连: "; RI "$CA" -p 63999 PING 2>&1 || true

echo "== 9 可退：按写序号把双方覆盖回真实最后一次写 =="
RI "$CA" SET l165:reg B:第5次写 >/dev/null; RI "$CA" SET l165:reg:ts 105 >/dev/null
RI "$CB" SET l165:reg B:第5次写 >/dev/null; RI "$CB" SET l165:reg:ts 105 >/dev/null
echo "A now=$(RI "$CA" GET l165:reg) ts=$(RI "$CA" GET l165:reg:ts)"
echo "B now=$(RI "$CB" GET l165:reg) ts=$(RI "$CB" GET l165:reg:ts)"
