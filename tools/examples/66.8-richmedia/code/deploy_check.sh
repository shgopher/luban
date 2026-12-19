#!/usr/bin/env bash
# 66.8 生产版：Redis 8.10.2 存分片会话 + nginx 1.26-alpine 当对象存储/分发层
cd "$(dirname "$0")"
# 在宿主机执行（需要本机有 redis-cli 与 curl）
set -u
R="redis-cli -p 16388"
BASE="http://127.0.0.1:39088"
HTML="${LUBAN668_HTML:-/tmp/luban668-html}"

$R flushall >/dev/null

echo "## 1) init：上传会话写元数据，24h 过期"
$R hset upload:u1:up-1 status uploading chunk_size 4000000 total_parts 3 size 10000000 >/dev/null
$R expire upload:u1:up-1 86400 >/dev/null
echo "status=$($R hget upload:u1:up-1 status) total_parts=$($R hget upload:u1:up-1 total_parts) ttl=$($R ttl upload:u1:up-1)"

echo "## 2) 上传片 1：Lua 返回 1（新分片）"
RES=$($R --eval put_part.lua upload:u1:up-1:parts , 1 126185b68365)
echo "put part1 -> $RES"
echo "hlen -> $($R hlen upload:u1:up-1:parts)"

echo "## 3) 断线续传：先查已传分片，只补缺的 2 片"
echo "hkeys -> $($R hkeys upload:u1:up-1:parts | tr '\n' ' ')"
$R --eval put_part.lua upload:u1:up-1:parts , 2 3c58f4d1a000 >/dev/null
$R --eval put_part.lua upload:u1:up-1:parts , 3 9a11c0ffee00 >/dev/null
echo "补传 2 片后 hlen -> $($R hlen upload:u1:up-1:parts)"

echo "## 4) 幂等与冲突：同片同 sha 返回 0，同片不同 sha 返回 -1"
echo "重传片 2（同 sha）-> $($R --eval put_part.lua upload:u1:up-1:parts , 2 3c58f4d1a000)"
echo "片 2 换一个 sha -> $($R --eval put_part.lua upload:u1:up-1:parts , 2 deadbeef0000)"

echo "## 5) 合并闸门：分片数齐了才置 merged，并写对象文件供 nginx 分发"
if [ "$($R hlen upload:u1:up-1:parts)" = "$($R hget upload:u1:up-1 total_parts)" ]; then
  $R hset upload:u1:up-1 status merged >/dev/null
fi
echo "merge 后 status -> $($R hget upload:u1:up-1 status)"
mkdir -p "$HTML/obj"
printf '\xff\xd8\xff\xe0' > "$HTML/obj/up-1.jpg"
head -c 4096 /dev/zero | tr '\0' 'A' >> "$HTML/obj/up-1.jpg"

echo "## 6) 分发层：nginx 206 Range、缓存头、nosniff 与 416"
curl -s -o /dev/null -w "range 0-3 -> HTTP %{http_code} type=%{content_type} bytes=%{size_download}\n" \
  -r 0-3 "$BASE/obj/up-1.jpg"
curl -sI "$BASE/obj/up-1.jpg" | grep -iE '^(HTTP/|content-type|content-length|accept-ranges|cache-control|x-content-type-options)' | tr -d '\r'
curl -s -o /dev/null -w "越界 Range -> HTTP %{http_code}\n" -r 99999-100000 "$BASE/obj/up-1.jpg"

echo "## 7) 失败路径 1：扩展名是 .jpg、魔数是 MZ 的可执行文件"
head -c 16 /dev/zero | tr '\0' 'M' > "$HTML/obj/up-2.jpg"
printf 'MZ' | dd of="$HTML/obj/up-2.jpg" bs=1 count=2 conv=notrunc 2>/dev/null
MAGIC=$(od -An -tx1 -N2 "$HTML/obj/up-2.jpg" | tr -d ' \n')
if [ "$MAGIC" = "ffd8" ]; then echo "魔数 $MAGIC → 接受"; else echo "魔数 ${MAGIC}（不是 ffd8）→ 拒收 415，对象不登记"; fi

echo "## 8) 失败路径 2：上传会话过期后续传"
$R hset upload:u1:up-old status uploading >/dev/null
$R pexpire upload:u1:up-old 300 >/dev/null
sleep 0.5
echo "过期会话 exists -> $($R exists upload:u1:up-old)（续传按 404 处理，重新 init 拿新 upload_id）"

echo "## 9) 失败路径 3：超过单文件上限（100 MiB = 104857600 B）"
SIZE=209715200
if [ "$SIZE" -gt 104857600 ]; then echo "size=$SIZE > 104857600 → 413 拒绝，不分配 upload_id"; fi

echo "## 10) 可退开关：upload_mode multipart → 回滚 direct"
$R set media:upload_mode multipart >/dev/null
echo "当前模式 -> $($R get media:upload_mode)"
$R set media:upload_mode direct >/dev/null
echo "回滚后模式 -> $($R get media:upload_mode)"