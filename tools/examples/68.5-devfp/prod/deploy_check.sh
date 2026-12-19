#!/usr/bin/env bash
# 生产版：Redis 7.4.12 跑通“同一指纹多账号”判定、三条失败路径与退路。
# 需要 Docker。容器、数据卷都由本脚本创建并在结束时删除。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
C="luban685-redis"
E="luban685-ephemeral"
IMAGE="redis:7.4.12-alpine"
WIN=600000          # 窗口 10 分钟（毫秒）
LIMIT=3             # 窗口内最多 3 个账号；超过就送灰名单/人工复核
T0=1700000000000    # 固定起点，保证每次输出一致（生产里是 time.Now().UnixMilli()）

cleanup() {
  docker rm -f "$C" "$E" >/dev/null 2>&1 || true
  docker volume rm luban685-data >/dev/null 2>&1 || true
}
cleanup
trap cleanup EXIT

cli() { docker exec "$C" redis-cli --raw "$@"; }

ev() { # ev <容器> <毫秒时间> <账号> <指纹名>
  local c="$1" now="$2" acct="$3" fp="$4"
  docker exec "$c" redis-cli --raw --eval /record.lua \
    "devfp:win:$fp" devfp:mode "devfp:lastfp:$acct" , "$now" "$acct" "$WIN" "$LIMIT" "$fp"
}

wait_ready() { # wait_ready <容器>
  for _ in $(seq 1 50); do
    if [ "$(docker exec "$1" redis-cli --raw PING 2>/dev/null)" = "PONG" ]; then return 0; fi
    sleep 0.2
  done
  echo "redis $1 not ready" >&2
  return 1
}

echo "== 环境 =="
docker --version
docker image inspect --format '{{.Id}}' "$IMAGE" | cut -c1-19

echo "== 起一个开启 AOF 的 Redis 7.4.12 容器 =="
docker run -d --name "$C" --network none -v luban685-data:/data "$IMAGE" \
  redis-server --appendonly yes --appendfsync everysec --save "" >/dev/null
wait_ready "$C"
docker cp "$SCRIPT_DIR/record.lua" "$C:/record.lua" >/dev/null
cli INFO server | grep '^redis_version' | tr -d '\r'

echo "== 主流程：同一指纹 fp:9f2c，10 分钟内来了 4 个账号（阈值 3，enforce） =="
cli SET devfp:mode enforce >/dev/null
ev "$C" $T0 u1 fp:9f2c
ev "$C" $((T0 + 60000)) u2 fp:9f2c
ev "$C" $((T0 + 120000)) u3 fp:9f2c
ev "$C" $((T0 + 180000)) u4 fp:9f2c
echo "u1 在窗口内再来一次（同一账号只刷新时间，不重复计数）："
ev "$C" $((T0 + 240000)) u1 fp:9f2c
echo "窗口滑到 T0+15 分钟（10 分钟前的 4 条记录都过期了）："
ev "$C" $((T0 + 900000)) u1 fp:9f2c
echo "此时 ZCARD=$(cli ZCARD devfp:win:fp:9f2c) TTL=$(cli TTL devfp:win:fp:9f2c)"

echo "== 可退：总开关切到 observe 只记 would_gray，不处置 =="
cli SET devfp:mode observe >/dev/null
cli DEL devfp:win:fp:9f2c >/dev/null
ev "$C" $T0 u1 fp:9f2c
ev "$C" $((T0 + 1000)) u2 fp:9f2c
ev "$C" $((T0 + 2000)) u3 fp:9f2c
ev "$C" $((T0 + 3000)) u4 fp:9f2c
echo "切回 enforce，同一指纹再来第 5 个账号："
cli SET devfp:mode enforce >/dev/null
ev "$C" $((T0 + 4000)) u5 fp:9f2c

echo "== 失败路径 1：只拿“机型+系统”当指纹，4 台正常设备被并成一个团伙 =="
T2=$((T0 + 3600000))
COARSE="fp:coarse-A17-16.2"
ev "$C" $T2 u10 "$COARSE"
ev "$C" $((T2 + 1000)) u11 "$COARSE"
ev "$C" $((T2 + 2000)) u12 "$COARSE"
ev "$C" $((T2 + 3000)) u13 "$COARSE"
echo "切换指纹规则前清掉 lastfp（否则老设备都会报一次漂移）："
cli DEL devfp:lastfp:u10 devfp:lastfp:u11 devfp:lastfp:u12 devfp:lastfp:u13 >/dev/null
echo "补上 Canvas 与传感器后（4 台设备各自一个指纹）："
ev "$C" $((T2 + 4000)) u10 fp:fine-9f2c
ev "$C" $((T2 + 5000)) u11 fp:fine-83b1
ev "$C" $((T2 + 6000)) u12 fp:fine-4d70
ev "$C" $((T2 + 7000)) u13 fp:fine-77aa

echo "== 失败路径 2：改机/刷机后指纹变了，同一账号看起来像新设备 =="
T3=$((T0 + 7200000))
ev "$C" $T3 u1 fp:77aa
echo "新指纹窗口里只有 u1 自己：ZCARD=$(cli ZCARD devfp:win:fp:77aa)"

echo "== 失败路径 3：不开 AOF，Redis 重启后窗口计数清零 =="
docker run -d --name "$E" --network none "$IMAGE" \
  redis-server --appendonly no --save "" >/dev/null
wait_ready "$E"
docker cp "$SCRIPT_DIR/record.lua" "$E:/record.lua" >/dev/null
docker exec "$E" redis-cli --raw SET devfp:mode enforce >/dev/null

T4=$((T0 + 10800000))
echo "开启了 AOF 的 luban685-redis，重启前记 3 个账号："
ev "$C" $T4 u21 fp:persist
ev "$C" $((T4 + 1000)) u22 fp:persist
ev "$C" $((T4 + 2000)) u23 fp:persist
echo "重启前 ZCARD=$(cli ZCARD devfp:win:fp:persist)"
docker restart "$C" >/dev/null
wait_ready "$C"
echo "重启后 ZCARD=$(cli ZCARD devfp:win:fp:persist)"

echo "没开 AOF 的 luban685-ephemeral，重启前记 3 个账号："
ev "$E" $T4 u31 fp:mem
ev "$E" $((T4 + 1000)) u32 fp:mem
ev "$E" $((T4 + 2000)) u33 fp:mem
echo "重启前 ZCARD=$(docker exec "$E" redis-cli --raw ZCARD devfp:win:fp:mem)"
docker restart "$E" >/dev/null
wait_ready "$E"
echo "重启后 ZCARD=$(docker exec "$E" redis-cli --raw ZCARD devfp:win:fp:mem)"

echo "== 可退：清掉一条被误判的指纹窗口 =="
cli DEL "devfp:win:$COARSE" >/dev/null
echo "误判指纹 EXISTS=$(cli EXISTS "devfp:win:$COARSE") 当前模式 mode=$(cli GET devfp:mode)"

echo "== 清理 =="
cleanup
trap - EXIT
bash "$SCRIPT_DIR/teardown.sh"