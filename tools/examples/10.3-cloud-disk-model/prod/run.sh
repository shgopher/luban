#!/bin/bash
# 云盘三数：真机 fio 量 IOPS / 吞吐 / 延迟，验证「先撞哪堵墙」。
# 在自建目录运行，不删除远程任何已有文件；测试文件留在 $D 供复核。
set -u
D="$(cd "$(dirname "$0")/.." && pwd)"          # 示例目录自身
F="$D/fio.test"
[ -f "$F" ] || dd if=/dev/zero of="$F" bs=1M count=256 status=none

echo "=== ENV ==="
grep PRETTY_NAME /etc/os-release
uname -r
fio --version
echo "nproc=$(nproc)"
echo "testfile=$F"

# fio 的 JSON 前面会带 note 行，取第一个 { 起的子串再解析
measure() {
  local name="$1" rw="$2" bs="$3" qd="$4"
  fio --name="$name" --rw="$rw" --bs="$bs" --ioengine=libaio \
      --iodepth="$qd" --numjobs=1 --filename="$F" --size=256m \
      --runtime=8 --time_based --output-format=json > "$D/$name.json" 2>"$D/$name.err"
  local rc=$?
  printf 'fio_exit=%d\n' "$rc"
  python3 -c "
import json
s=open('$D/$name.json').read(); d=json.loads(s[s.index('{'):]); r=d['jobs'][0]['read']
pct=r['clat_ns']['percentile']
print('IOPS=%.2f 吞吐=%.1fMB/s 延迟均值=%.3fms clat_p50=%.3fms clat_p99=%.3fms QD=%d' % (
    r['iops'], r['bw']/1024, r['lat_ns']['mean']/1e6,
    float(pct['50.000000'])/1e6, float(pct['99.000000'])/1e6, $qd))
"
}

echo "=== A 4K 随机读 QD=1（队列深度墙） ==="
measure a randread 4k 1
echo "=== B 4K 随机读 QD=32（IOPS 墙） ==="
measure b randread 4k 32
echo "=== C 1M 顺序读 QD=32（带宽墙） ==="
measure c read 1m 32

echo "=== FAIL 1 非法 rw ==="
fio --name=e1 --rw=notarealmode --bs=4k --filename="$F" --size=1m \
    --output-format=json > "$D/e1.json" 2>"$D/e1.err"
echo "exit=$?  $(grep -m1 'failed parsing' "$D/e1.err")"

echo "=== FAIL 2 非法 ioengine ==="
fio --name=e2 --rw=randread --bs=4k --ioengine=no_such_engine --filename="$F" \
    --size=1m --output-format=json > "$D/e2.json" 2>"$D/e2.err"
echo "exit=$?  $(grep -m1 'not loadable' "$D/e2.err")"

echo "=== FAIL 3 默认 sync 引擎吞掉 QD ==="
fio --name=e3 --rw=randread --bs=4k --iodepth=32 --filename="$F" --size=1m \
    --output-format=json > "$D/e3.json" 2>/dev/null
echo "warning=$(head -1 "$D/e3.json")"

echo "=== DRY RUN 回退：只解析不跑 ==="
fio --parse-only --name=dry --rw=randread --bs=4k --ioengine=libaio \
    --iodepth=32 --filename="$F" --size=256m --output-format=json > /dev/null 2>"$D/dry.err"
echo "exit=$?"
