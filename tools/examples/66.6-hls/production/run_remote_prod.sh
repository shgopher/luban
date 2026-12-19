#!/usr/bin/env bash
# 66.6 生产链路实跑：MediaMTX 1.22.1（RTMP 接入）+ ffmpeg 7.1（拉流转码/HLS）+ nginx 1.26-alpine（分发）
# 运行环境：远程 Ubuntu，1 vCPU（与其他任务共享），Docker 29.10.2
set -uo pipefail
ROOT=/root/luban666
P=$ROOT/work/prod
H=$ROOT/work/ffmpeg
NET=luban666-net
MTX=bluenviron/mediamtx:1.22.1
FFIMG=mwader/static-ffmpeg:7.1
NGX=nginx:1.26-alpine
FF() { docker run --rm --network "$NET" -v "$H":/work --workdir /work --entrypoint /ffmpeg "$FFIMG" "$@"; }
FP() { docker run --rm --network "$NET" --entrypoint /ffprobe "$FFIMG" "$@"; }
at() { date -u +%H:%M:%S; }

cleanup_containers() {
  docker rm -f luban666-mtx luban666-nginx luban666-push luban666-transcode luban666-transcode-copy >/dev/null 2>&1 || true
}
cleanup_containers
mkdir -p "$P/mtx" "$P/hls/360p" "$P/hls/180p" "$P/hls/direct"
cp "$ROOT/mediamtx.yml" "$P/mtx/mediamtx.yml"
docker network create "$NET" >/dev/null 2>&1 || true

echo "=== 0. 生产环境 ==="
docker --version
echo "宿主机: $(uname -sr)  $(nproc) vCPU  $(free -m | awk '/Mem:/{print $2"MB"}')"
printf "镜像: %s=%s  %s=%s  %s=%s\n" \
  "$FFIMG" "$(docker image inspect -f '{{.Id}}' "$FFIMG" | cut -c8-19)" \
  "$MTX" "$(docker image inspect -f '{{.Id}}' "$MTX" | cut -c8-19)" \
  "$NGX" "$(docker image inspect -f '{{.Id}}' "$NGX" | cut -c8-19)"

echo
echo "=== 1. 启动接入层 MediaMTX（RTMP 1935→宿主 39935，自带 HLS 8888→39888）==="
docker run -d --name luban666-mtx --network "$NET" --restart unless-stopped \
  -v "$P/mtx/mediamtx.yml:/mediamtx.yml:ro" \
  -p 127.0.0.1:39935:1935 -p 127.0.0.1:39888:8888 "$MTX" >/dev/null
sleep 1.5
docker logs luban666-mtx 2>&1 | grep -E "listener opened|RTMP|HLS|ERR" | head -8

echo
echo "=== 2. 启动分发层 nginx（39080→80，只读挂 HLS 目录）==="
docker run -d --name luban666-nginx --network "$NET" \
  -v "$P/hls:/usr/share/nginx/html:ro" -p 127.0.0.1:39080:80 "$NGX" >/dev/null
sleep 1
echo "nginx 版本: $(docker exec luban666-nginx nginx -v 2>&1)"

echo
echo "=== 3. 推流端：ffmpeg 循环推 640x360 H.264+AAC 到 rtmp://luban666-mtx:1935/live/demo ==="
docker run -d --name luban666-push --network "$NET" \
  -v "$H":/work --workdir /work --entrypoint /ffmpeg "$FFIMG" \
  -hide_banner -loglevel warning -re -stream_loop -1 -i /work/src_360p30.mp4 \
  -vf scale=640:360 -c:v libx264 -preset ultrafast -g 60 -keyint_min 60 -sc_threshold 0 \
  -b:v 500k -maxrate 500k -bufsize 1000k -c:a aac -b:a 64k -ar 48000 -ac 2 \
  -f flv rtmp://luban666-mtx:1935/live/demo >/dev/null
for i in $(seq 1 15); do
  if docker logs luban666-mtx 2>&1 | grep -q "live/demo.*ready\|stream is available\|is publishing"; then break; fi
  sleep 0.5
done
echo "[$(at)] MediaMTX 日志（接入成功）:"
docker logs luban666-mtx 2>&1 | grep -E "live/demo" | tail -4

echo
echo "=== 4. 转码端：MediaMTX 拉流 → 一次解码两档 360p/180p → HLS 切到 nginx 目录 ==="
docker run -d --name luban666-transcode --network "$NET" \
  -v "$P/hls:/hls" --entrypoint /ffmpeg "$FFIMG" \
  -hide_banner -loglevel warning -y -i rtmp://luban666-mtx:1935/live/demo \
  -filter_complex "[0:v]split=2[v0][v1s];[v1s]scale=320:180[v1]" \
  -map "[v0]" -map 0:a:0 -map "[v1]" -map 0:a:0 \
  -c:v:0 libx264 -preset ultrafast -profile:v:0 main -pix_fmt yuv420p -b:v:0 400k -maxrate:v:0 400k -bufsize:v:0 800k \
  -c:v:1 libx264 -preset ultrafast -profile:v:1 main -pix_fmt yuv420p -b:v:1 150k -maxrate:v:1 150k -bufsize:v:1 300k \
  -g 60 -keyint_min 60 -sc_threshold 0 -c:a aac -b:a 64k -ac 2 \
  -f hls -hls_time 2 -hls_list_size 6 -hls_flags delete_segments+independent_segments+program_date_time \
  -hls_segment_filename "/hls/%v/seg_%03d.ts" \
  -master_pl_name master.m3u8 -var_stream_map "v:0,a:0,name:360p v:1,a:1,name:180p" \
  "/hls/%v/index.m3u8" >/dev/null

t0=$(date +%s)
ok=0
for i in $(seq 1 40); do
  if curl -fs http://127.0.0.1:39080/master.m3u8 >/dev/null 2>&1 && \
     curl -fs http://127.0.0.1:39080/360p/index.m3u8 2>/dev/null | grep -q "seg_001.ts"; then ok=1; break; fi
  sleep 0.5
done
echo "[$(at)] 启动转码→nginx 能取到含 2 片的 360p 播放列表: ${ok}（等待 $(( $(date +%s) - t0 ))s）"
echo "--- master.m3u8（经 nginx :39080）---"
curl -fs http://127.0.0.1:39080/master.m3u8
echo "--- 360p/index.m3u8 前 12 行 ---"
curl -fs http://127.0.0.1:39080/360p/index.m3u8 | head -12
echo "--- ffprobe 经 nginx 拉 360p HLS ---"
FP -v error -show_entries stream=codec_name,width,height -show_entries format=duration,bit_rate -of csv=p=0 http://luban666-nginx/360p/index.m3u8 2>&1 | head -4
echo "--- 首片 360p ffprobe（经 nginx HTTP）---"
FP -v error -show_entries stream=codec_name,width,height -show_entries format=duration,size,bit_rate -of csv=p=0 http://luban666-nginx/360p/seg_000.ts 2>&1 | head -4
echo "--- 转码端日志（失败/警告若有）---"
docker logs luban666-transcode 2>&1 | tail -3
echo "--- MediaMTX 自带 HLS（:39888）也可独立播放 ---"
curl -fs http://127.0.0.1:39888/live/demo/index.m3u8 | head -6
FP -v error -show_entries stream=codec_name,width,height -of csv=p=0 http://luban666-mtx:8888/live/demo/index.m3u8 2>&1 | head -2

echo
echo "=== 5. 失败路径 A：同一路径第二路推流 ==="
docker rm -f luban666-push2 >/dev/null 2>&1 || true
timeout 6 docker run --rm --name luban666-push2 --network "$NET" -v "$H":/work --workdir /work --entrypoint /ffmpeg "$FFIMG" \
  -hide_banner -loglevel error -re -i /work/src_360p30.mp4 -t 3 -c:v libx264 -preset ultrafast -g 60 -c:a aac -f flv rtmp://luban666-mtx:1935/live/demo > /root/luban666/push2.log 2>&1
echo "第二路推流退出码=$?；输出（前 6 行）:"
head -6 /root/luban666/push2.log
docker rm -f luban666-push2 >/dev/null 2>&1 || true
echo "MediaMTX 对重复推流的日志:"
docker logs luban666-mtx 2>&1 | tail -8

echo
echo "=== 6. 失败路径 B：转码进程被杀后，边缘 HLS 停更，接入层自带 HLS 仍可播 ==="
docker stop luban666-transcode >/dev/null
sleep 4
s1=$(curl -fs http://127.0.0.1:39080/360p/index.m3u8 | grep -E "MEDIA-SEQUENCE|seg_" | tail -1)
m1=$(curl -fs http://127.0.0.1:39080/360p/index.m3u8 | grep MEDIA-SEQUENCE)
n1=$(curl -fs http://127.0.0.1:39080/360p/index.m3u8 | grep -c "\.ts")
sleep 5
s2=$(curl -fs http://127.0.0.1:39080/360p/index.m3u8 | grep -E "MEDIA-SEQUENCE|seg_" | tail -1)
m2=$(curl -fs http://127.0.0.1:39080/360p/index.m3u8 | grep MEDIA-SEQUENCE)
n2=$(curl -fs http://127.0.0.1:39080/360p/index.m3u8 | grep -c "\.ts")
echo "边缘 HLS 4s 前: $m1 片数=$n1 末条=$s1"
echo "边缘 HLS 5s 后: $m2 片数=$n2 末条=$s2"
echo "接入层自带 HLS 5s 后仍可 ffprobe:"
FP -v error -show_entries stream=codec_name,width,height -of csv=p=0 http://luban666-mtx:8888/live/demo/index.m3u8 2>&1 | head -2
echo "--- nginx 404（不存在的档位）---"
curl -s -o /dev/null -w "GET /720p/index.m3u8 → HTTP %{http_code}\n" http://127.0.0.1:39080/720p/index.m3u8
echo "--- 错误路径 HLS 请求状态码 ---"
curl -s -o /dev/null -w "GET /live/demo/index.m3u8 (MediaMTX HLS) → HTTP %{http_code}\n" http://127.0.0.1:39888/live/demo/index.m3u8
curl -s -o /dev/null -w "GET /nosuch/index.m3u8 (MediaMTX HLS) → HTTP %{http_code}\n" http://127.0.0.1:39888/nosuch/index.m3u8
FP -v error -show_entries stream=codec_name -of csv=p=0 http://luban666-mtx:8888/nosuch/index.m3u8 2>&1 | head -2

echo
echo "=== 7. 回退：把转码切成 -c copy 直通，重新出 HLS（/direct） ==="
t0=$(date +%s)
docker run -d --name luban666-transcode-copy --network "$NET" \
  -v "$P/hls:/hls" --entrypoint /ffmpeg "$FFIMG" \
  -hide_banner -loglevel warning -y -i rtmp://luban666-mtx:1935/live/demo \
  -c copy -f hls -hls_time 2 -hls_list_size 6 -hls_flags delete_segments+independent_segments \
  -hls_segment_filename "/hls/direct/seg_%03d.ts" "/hls/direct/index.m3u8" >/dev/null
ok2=0
for i in $(seq 1 30); do
  if curl -fs http://127.0.0.1:39080/direct/index.m3u8 2>/dev/null | grep -q "seg_001.ts"; then ok2=1; break; fi
  sleep 0.5
done
echo "[$(at)] 启动直通→边缘能取到含 2 片的播放列表: ${ok2}（耗时 $(( $(date +%s) - t0 ))s）"
curl -fs http://127.0.0.1:39080/direct/index.m3u8 | head -8
echo "--- 直通首片 ffprobe ---"
FP -v error -show_entries stream=codec_name,width,height -show_entries format=duration,size,bit_rate -of csv=p=0 http://luban666-nginx/direct/seg_000.ts 2>&1 | head -3
echo "--- 直通容器日志 ---"
docker logs luban666-transcode-copy 2>&1 | tail -3

echo
echo "=== 8. 容器状态 ==="
docker ps --filter name=luban666- --format "{{.Names}}\t{{.Status}}\t{{.Image}}"
echo "=== PROD DONE $(date -u +%FT%TZ) ==="