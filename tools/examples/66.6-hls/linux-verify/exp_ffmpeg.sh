#!/usr/bin/env bash
# 66.6 远程 Ubuntu Docker 复验（轻量版，适配 1 vCPU 共享主机）
# 镜像：mwader/static-ffmpeg:7.1（ffmpeg/ffprobe 7.1）
# 覆盖：源生成 / GOP 对齐四组 / TS vs fMP4 / 一次解码两档 / 编码器预读延迟
set -uo pipefail
ROOT=/root/luban666
W=$ROOT/work/ffmpeg
mkdir -p "$W"/{gop/g1,gop/g2,gop/g3,gop/g4,fmp4,live/default,live/zerolatency,ladder/360p,ladder/180p}

FF() { docker run --rm --network none -v "$W":/work --workdir /work --entrypoint /ffmpeg mwader/static-ffmpeg:7.1 "$@"; }
FP() { docker run --rm --network none -v "$W":/work --workdir /work --entrypoint /ffprobe mwader/static-ffmpeg:7.1 "$@"; }
now() { date +%s; }

echo "=== 0. 环境 ==="
uname -srm
docker --version
echo "nproc=$(nproc)  uptime=$(uptime | sed 's/.*load average/load average/')"
FF -hide_banner -version 2>&1 | head -1
FP -hide_banner -version 2>&1 | head -1

echo
echo "=== 1. 生成 12s / 640x360 / 30fps / 2s GOP 源 ==="
t0=$(now)
FF -hide_banner -y \
  -f lavfi -i "testsrc2=size=640x360:rate=30:duration=12" \
  -f lavfi -i "sine=frequency=440:sample_rate=48000:duration=12" \
  -c:v libx264 -preset ultrafast -crf 26 -pix_fmt yuv420p \
  -g 60 -keyint_min 60 -sc_threshold 0 \
  -c:a aac -b:a 64k -ac 2 -movflags +faststart -benchmark \
  /work/src_360p30.mp4 2>&1 | grep -E "bench: (utime|rtime)|frame=" | tail -2
echo "源生成耗时: $(( $(now) - t0 ))s"
FP -v error -show_entries format=duration,size,bit_rate \
  -show_entries stream=codec_name,width,height,avg_frame_rate,nb_frames \
  -of default=noprint_wrappers=1 /work/src_360p30.mp4
echo "关键帧时间(前 8 个): $(FP -v error -select_streams v:0 -skip_frame nokey -show_entries frame=pts_time -of csv=p=0 /work/src_360p30.mp4 2>/dev/null | tr -d ',' | head -8 | tr '\n' ' ')"

echo
echo "=== 2. GOP 与切片对齐：g1 2s / g2 1s / g3 1.5s / g4 抖动源 copy ==="
COMMON="-hide_banner -loglevel error -y -i /work/src_360p30.mp4 -c:v libx264 -preset ultrafast -profile:v main -pix_fmt yuv420p -b:v 400k -maxrate 400k -bufsize 800k -an"
t0=$(now)
FF $COMMON -g 60 -keyint_min 60 -sc_threshold 0 -f hls -hls_time 2 -hls_playlist_type vod -hls_segment_type mpegts -hls_segment_filename "/work/gop/g1/seg_%03d.ts" /work/gop/g1/index.m3u8
FF $COMMON -g 30 -keyint_min 30 -sc_threshold 0 -f hls -hls_time 2 -hls_playlist_type vod -hls_segment_type mpegts -hls_segment_filename "/work/gop/g2/seg_%03d.ts" /work/gop/g2/index.m3u8
FF $COMMON -g 45 -keyint_min 45 -sc_threshold 0 -f hls -hls_time 2 -hls_playlist_type vod -hls_segment_type mpegts -hls_segment_filename "/work/gop/g3/seg_%03d.ts" /work/gop/g3/index.m3u8
echo "g1-g3 转码耗时: $(( $(now) - t0 ))s"

KF=$(python3 - <<'PY'
import random
random.seed(20261121)
t, out = 0.0, ["0"]
while True:
    t += random.uniform(1.2, 2.8)
    if t >= 11.5:
        break
    out.append(f"{t:.2f}")
print(",".join(out))
PY
)
echo "强制关键帧时间点: $(echo "$KF" | tr ',' ' ')"
FF $COMMON -g 60 -keyint_min 15 -sc_threshold 40 -force_key_frames "$KF" /work/jitter.mp4
echo "--- 抖动源关键帧（ffprobe）---"
FP -v error -select_streams v:0 -skip_frame nokey -show_entries frame=pts_time -of csv=p=0 /work/jitter.mp4 2>/dev/null | tr -d ',' > /work/gop/g4_keyframes.txt
python3 - /work/gop/g4_keyframes.txt <<'PY'
import sys
ts=[float(x) for x in open(sys.argv[1]).read().split()]
gaps=[round(b-a,3) for a,b in zip(ts,ts[1:])]
print(f"关键帧数={len(ts)} 间隔 min={min(gaps)}s max={max(gaps)}s 均值={sum(gaps)/len(gaps):.3f}s")
print("关键帧时间: "+" ".join(f"{t:g}" for t in ts))
PY
FF -hide_banner -loglevel error -y -i /work/jitter.mp4 -c copy -f hls -hls_time 2 -hls_playlist_type vod -hls_segment_type mpegts -hls_segment_filename "/work/gop/g4/seg_%03d.ts" /work/gop/g4/index.m3u8

echo "--- 四组 EXTINF 统计（目标都是 2s）---"
python3 "$ROOT/parse_hls.py" \
  "$W/gop/g1/index.m3u8" "$W/gop/g2/index.m3u8" "$W/gop/g3/index.m3u8" "$W/gop/g4/index.m3u8" --seq
echo "--- 各组 TARGETDURATION 与首 4 片 ---"
for g in g1 g2 g3 g4; do
  echo -n "$g: "
  grep -E '^#EXT-X-TARGETDURATION|^#EXTINF' "$W/gop/$g/index.m3u8" | head -5 | tr '\n' ' '
  echo
done
echo "抖动源切片与关键帧对拍（Python 复算切点）:"
python3 - "$W/gop/g4_keyframes.txt" "$W/gop/g4/index.m3u8" <<'PY'
import re, sys
keys=[float(x) for x in open(sys.argv[1]).read().split()]
text=open(sys.argv[2]).read()
extinf=[float(x) for x in re.findall(r"#EXTINF:([0-9.]+)", text)]
# 规则同 principle/main.go：第 i 片终点 = 第一个 >= i*2 的关键帧
cuts, i, seg = [], 1, 1
while i < len(keys):
    while i < len(keys) and keys[i] < seg*2 - 1e-9:
        i += 1
    if i >= len(keys):
        break
    cuts.append(keys[i]); seg += 1; i += 1
sim = [round(b-a,3) for a,b in zip([0.0]+cuts, cuts)]
print("ffmpeg  EXTINF:", [round(x,2) for x in extinf])
print("规则复算     :", [round(x,2) for x in sim])
print("最大误差(s)  :", max(abs(a-b) for a,b in zip(extinf, sim)))
PY

echo
echo "=== 3. TS vs fMP4 ==="
FF -hide_banner -loglevel error -y -i /work/src_360p30.mp4 \
  -c:v libx264 -preset ultrafast -profile:v main -pix_fmt yuv420p \
  -b:v 300k -maxrate 300k -bufsize 600k -g 60 -keyint_min 60 -sc_threshold 0 -an \
  -f hls -hls_time 2 -hls_playlist_type vod -hls_segment_type fmp4 \
  -hls_fmp4_init_filename init.mp4 -hls_segment_filename "/work/fmp4/seg_%03d.m4s" \
  /work/fmp4/index.m3u8
echo "--- fMP4 播放列表前 9 行 ---"
head -9 "$W/fmp4/index.m3u8"
echo "--- TS 播放列表前 3 行 ---"
head -3 "$W/gop/g1/index.m3u8"
echo "fMP4 目录文件数: $(ls "$W/fmp4" | wc -l | tr -d ' ')"
echo -n "ffprobe init.mp4: "; FP -v error -show_entries format=duration,size -of default=noprint_wrappers=1 /work/fmp4/init.mp4 2>&1 | head -3 | tr '\n' ' '; echo
echo "init.mp4 大小: $(stat -c '%s' "$W/fmp4/init.mp4") 字节"
cat "$W/fmp4/init.mp4" "$W/fmp4/seg_000.m4s" > "$W/fmp4/joined.mp4"
echo "--- cat init.mp4 seg_000.m4s → joined.mp4 ---"
FP -v error -show_entries format=duration,size -show_entries stream=codec_name,width,height -of default=noprint_wrappers=1 /work/fmp4/joined.mp4

echo
echo "=== 4. 一次解码两档输出（360p 400k + 180p 150k，HLS TS 2s）==="
t0=$(now)
FF -hide_banner -loglevel error -y -i /work/src_360p30.mp4 \
  -filter_complex "[0:v]split=2[v0][v1s];[v1s]scale=320:180[v1]" \
  -map "[v0]" -map 0:a:0 -map "[v1]" -map 0:a:0 \
  -c:v:0 libx264 -preset ultrafast -profile:v:0 main -pix_fmt yuv420p -b:v:0 400k -maxrate:v:0 400k -bufsize:v:0 800k \
  -c:v:1 libx264 -preset ultrafast -profile:v:1 main -pix_fmt yuv420p -b:v:1 150k -maxrate:v:1 150k -bufsize:v:1 300k \
  -g 60 -keyint_min 60 -sc_threshold 0 -c:a aac -b:a 64k -ac 2 \
  -f hls -hls_time 2 -hls_playlist_type vod -hls_segment_type mpegts \
  -hls_segment_filename "/work/ladder/%v/seg_%03d.ts" \
  -master_pl_name master.m3u8 -var_stream_map "v:0,a:0,name=360p v:1,a:1,name=180p" \
  /work/ladder/%v/index.m3u8
echo "两档转码耗时: $(( $(now) - t0 ))s"
echo "--- master playlist ---"
cat "$W/ladder/master.m3u8"
python3 "$ROOT/parse_hls.py" "$W/ladder/360p/index.m3u8" "$W/ladder/180p/index.m3u8"
echo "--- 首片 ffprobe（360p / 180p）---"
for v in 360p 180p; do
  echo -n "$v: "
  FP -v error -show_entries stream=codec_name,width,height -show_entries format=duration,size,bit_rate -of csv=p=0 /work/ladder/$v/seg_000.ts | tr '\n' ' '; echo
done

echo
echo "=== 5. 编码器预读延迟：默认 vs -tune zerolatency（-re 实时输入 8s，320x180 veryfast）==="
measure() {
  name=$1; shift
  dir="$W/live/$name"
  rm -rf "$dir"; mkdir -p "$dir"
  python3 -u "$ROOT/poll_hls.py" "$dir/index.m3u8" 16 > "$ROOT/$name.poll" 2>&1 &
  local poll=$!
  sleep 0.3
  python3 -c 'import time; print(f"{time.time():.3f}")' > "$ROOT/$name.t0"
  FF -hide_banner -y -re -t 8 -i /work/src_360p30.mp4 -vf scale=320:180 \
    -c:v libx264 -preset veryfast -profile:v main -pix_fmt yuv420p \
    -b:v 300k -maxrate 300k -bufsize 600k -g 60 -keyint_min 60 -sc_threshold 0 -an \
    "$@" -f hls -hls_time 2 -hls_list_size 0 -hls_segment_type mpegts \
    -hls_segment_filename "$dir/seg_%03d.ts" "$dir/index.m3u8" > "$ROOT/$name.fflog" 2>&1
  wait "$poll" 2>/dev/null || true
  echo "[$name] $(grep -oE 'rc_lookahead=[0-9]+' "$ROOT/$name.fflog" | head -1) $(grep -oE 'bframes=[0-9]+' "$ROOT/$name.fflog" | head -1) $(grep -oE 'speed=[0-9.]+x' "$ROOT/$name.fflog" | tail -1)"
  python3 - "$ROOT/$name.poll" "$(cat "$ROOT/$name.t0")" "$name" <<'PY'
import re, sys
lines = open(sys.argv[1]).read().splitlines()
t0 = float(sys.argv[2]); name = sys.argv[3]
marks = []
for ln in lines:
    m = re.search(r"切片数=\s*(\d+)", ln); ep = re.search(r"epoch=([0-9.]+)", ln)
    if m and ep: marks.append((int(m.group(1)), float(ep.group(1)) - t0))
pos = [(n, d) for n, d in marks if n > 0]
print(f"[{name}] 起播→第 1 个切片进入播放列表: {pos[0][1]:.2f}s" if pos else f"[{name}] 没测到切片")
if len(pos) >= 2:
    gaps = [round(pos[i][1] - pos[i-1][1], 2) for i in range(1, len(pos))]
    print(f"[{name}] 之后每个切片的出现间隔: {gaps}")
PY
}
measure default
measure zerolatency -tune zerolatency
python3 "$ROOT/parse_hls.py" "$W/live/default/index.m3u8" "$W/live/zerolatency/index.m3u8"

echo
echo "=== DONE $(date -u +%FT%TZ) ==="