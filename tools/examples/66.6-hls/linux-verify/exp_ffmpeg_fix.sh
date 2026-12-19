#!/usr/bin/env bash
# 66.6 远程 Docker 补测：g4 关键帧对拍 / 一次解码两档 / 预读延迟
set -uo pipefail
ROOT=/root/luban666
H=$ROOT/work/ffmpeg          # 宿主机路径
W=/work                      # 容器内路径
FF() { docker run --rm --network none -v "$H":/work --workdir /work --entrypoint /ffmpeg mwader/static-ffmpeg:7.1 "$@"; }
FP() { docker run --rm --network none -v "$H":/work --workdir /work --entrypoint /ffprobe mwader/static-ffmpeg:7.1 "$@"; }

echo "=== FIX-1. g4 关键帧对拍 ==="
FP -v error -select_streams v:0 -skip_frame nokey -show_entries frame=pts_time -of csv=p=0 /work/jitter.mp4 2>/dev/null | tr -d ',' > "$H/gop/g4_keyframes.txt"
python3 - "$H/gop/g4_keyframes.txt" <<'PY'
import sys
ts=[float(x) for x in open(sys.argv[1]).read().split()]
gaps=[round(b-a,3) for a,b in zip(ts,ts[1:])]
print(f"关键帧数={len(ts)} 间隔 min={min(gaps)}s max={max(gaps)}s 均值={sum(gaps)/len(gaps):.3f}s")
print("关键帧时间: "+" ".join(f"{t:g}" for t in ts))
PY
python3 - "$H/gop/g4_keyframes.txt" "$H/gop/g4/index.m3u8" <<'PY'
import re, sys
keys=[float(x) for x in open(sys.argv[1]).read().split()]
text=open(sys.argv[2]).read()
extinf=[float(x) for x in re.findall(r"#EXTINF:([0-9.]+)", text)]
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
print("切片数 ffmpeg/复算:", len(extinf), len(sim))
PY

echo
echo "=== FIX-2. 一次解码两档输出（360p 400k + 180p 150k，HLS TS 2s）==="
rm -rf "$H/ladder"; mkdir -p "$H/ladder"
t0=$(date +%s)
FF -hide_banner -loglevel error -y -i /work/src_360p30.mp4 \
  -filter_complex "[0:v]split=2[v0][v1s];[v1s]scale=320:180[v1]" \
  -map "[v0]" -map 0:a:0 -map "[v1]" -map 0:a:0 \
  -c:v:0 libx264 -preset ultrafast -profile:v:0 main -pix_fmt yuv420p -b:v:0 400k -maxrate:v:0 400k -bufsize:v:0 800k \
  -c:v:1 libx264 -preset ultrafast -profile:v:1 main -pix_fmt yuv420p -b:v:1 150k -maxrate:v:1 150k -bufsize:v:1 300k \
  -g 60 -keyint_min 60 -sc_threshold 0 -c:a aac -b:a 64k -ac 2 \
  -f hls -hls_time 2 -hls_playlist_type vod -hls_segment_type mpegts \
  -hls_segment_filename "$W/ladder/%v/seg_%03d.ts" \
  -master_pl_name master.m3u8 -var_stream_map "v:0,a:0,name:360p v:1,a:1,name:180p" \
  "$W/ladder/%v/index.m3u8"
echo "两档转码耗时: $(( $(date +%s) - t0 ))s"
echo "--- master playlist ---"
cat "$H/ladder/master.m3u8"
python3 "$ROOT/parse_hls.py" "$H/ladder/360p/index.m3u8" "$H/ladder/180p/index.m3u8"
echo "--- 首片 ffprobe（360p / 180p）---"
for v in 360p 180p; do
  echo -n "$v: "
  FP -v error -show_entries stream=codec_name,width,height -show_entries format=duration,size,bit_rate -of csv=p=0 /work/ladder/$v/seg_000.ts | tr '\n' ' '; echo
done

echo
echo "=== FIX-3. 编码器预读延迟：默认 vs -tune zerolatency（160x90 veryfast，-re 8s）==="
measure() {
  name=$1; shift
  rm -rf "$H/live/$name"; mkdir -p "$H/live/$name"
  python3 -u "$ROOT/poll_hls.py" "$H/live/$name/index.m3u8" 14 > "$ROOT/$name.poll" 2>&1 &
  local poll=$!
  sleep 0.3
  python3 -c 'import time; print(f"{time.time():.3f}")' > "$ROOT/$name.t0"
  FF -hide_banner -y -re -t 8 -i /work/src_360p30.mp4 -vf scale=160:90 \
    -c:v libx264 -preset veryfast -profile:v main -pix_fmt yuv420p -threads 2 \
    -b:v 200k -maxrate 200k -bufsize 400k -g 60 -keyint_min 60 -sc_threshold 0 -an \
    "$@" -f hls -hls_time 2 -hls_list_size 0 -hls_segment_type mpegts \
    -hls_segment_filename "$W/live/$name/seg_%03d.ts" "$W/live/$name/index.m3u8" > "$ROOT/$name.fflog" 2>&1
  wait "$poll" 2>/dev/null || true
  echo "[$name] $(grep -oE 'rc_lookahead=[0-9]+' "$ROOT/$name.fflog" | head -1) $(grep -oE 'bframes=[0-9]+' "$ROOT/$name.fflog" | head -1) $(grep -oE 'speed=[0-9.]+x' "$ROOT/$name.fflog" | tail -1) 容器退出=$?"
  python3 - "$ROOT/$name.poll" "$(cat "$ROOT/$name.t0")" "$name" <<'PY'
import re, sys
lines = open(sys.argv[1]).read().splitlines()
t0 = float(sys.argv[2]); name = sys.argv[3]
marks = []
for ln in lines:
    m = re.search(r"切片数=\s*(\d+)", ln); ep = re.search(r"epoch=([0-9.]+)", ln)
    if m and ep: marks.append((int(m.group(1)), float(ep.group(1)) - t0))
pos = [(n, d) for n, d in marks if n > 0]
print(f"[{name}] 推流起点→第 1 个切片进入播放列表: {pos[0][1]:.2f}s" if pos else f"[{name}] 没测到切片")
if len(pos) >= 2:
    gaps = [round(pos[i][1] - pos[i-1][1], 2) for i in range(1, len(pos))]
    print(f"[{name}] 之后每个切片的出现间隔: {gaps}")
if pos:
    print(f"[{name}] 切片数={pos[-1][0]} 观测窗口={len(lines)} 行")
PY
}
measure default
measure zerolatency -tune zerolatency
python3 "$ROOT/parse_hls.py" "$H/live/default/index.m3u8" "$H/live/zerolatency/index.m3u8"
echo "=== FIX DONE $(date -u +%FT%TZ) ==="