#!/bin/bash
# 10.9 生产版探针：在真实 Linux 上量「访问模式」这一选型输入，并对真实对象服务发 HTTP 请求。
# 所有写入都在自建目录 /root/luban-109-verify-20261214/prod/ 内；对象写入自建路径 luban109/，
# 不动系统配置、不删既有数据。收尾只重命名自建目录里的文件，保留远端对象供复核。
set -u
BASE=/root/luban-109-verify-20261214/prod
mkdir -p "$BASE/data" "$BASE/out"
cd "$BASE" || exit 1
echo "===== ENV ====="
. /etc/os-release
echo "OS=$PRETTY_NAME kernel=$(uname -r) arch=$(uname -m)"
echo "fio=$(fio --version) sysstat=$(iostat -V 2>&1 | head -1 | awk '{print $2}')"
echo "go=$(go version | awk '{print $3}') nproc=$(nproc)"
echo "date=$(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "===== 1. iostat 量真实访问模式（块设备层） ====="
iostat -x 1 2 -o JSON > "$BASE/out/iostat.json" 2>"$BASE/out/iostat.err"
echo "[rc=$?] 采集 2 次，取最后一次 r/s w/s await %util："
python3 - "$BASE/out/iostat.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
stats=d['sysstat']['hosts'][0]['statistics']
last=stats[-1]['disk']
for x in last:
    name=x.get('disk_device','')
    if name in ('vda','vda1') or name.startswith('sd'):
        print("device=%s r/s=%s w/s=%s r_await_ms=%s w_await_ms=%s util%%=%s" %
              (name,x.get('r/s'),x.get('w/s'),x.get('r_await'),x.get('w_await'),x.get('util')))
PY

echo "===== 2. fio 对比：原地随机写（块擅长） vs 顺序大块读（对象/文件擅长） ====="
dd if=/dev/zero of="$BASE/data/test.img" bs=1M count=64 status=none
fio --name=randwrite --filename="$BASE/data/test.img" --rw=randwrite --bs=4k \
    --iodepth=32 --ioengine=libaio --direct=1 --size=32m --runtime=5 --time_based \
    --output-format=json --output="$BASE/out/fio-rand.json" >/dev/null 2>"$BASE/out/fio-rand.err"
echo "[randwrite rc=$?]"
python3 - "$BASE/out/fio-rand.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
j=d['jobs'][0]
print("randwrite: IOPS=%.0f bw=%.1fMB/s clat_p99.99=%.3fms" %
      (j['write']['iops'], j['write']['bw']/1024, j['write']['clat_ns']['percentile']['99.990000']/1e6))
PY
fio --name=seqread --filename="$BASE/data/test.img" --rw=read --bs=1M \
    --iodepth=1 --ioengine=libaio --direct=1 --size=64m \
    --output-format=json --output="$BASE/out/fio-seq.json" >/dev/null 2>"$BASE/out/fio-seq.err"
echo "[seqread rc=$?]"
python3 - "$BASE/out/fio-seq.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
j=d['jobs'][0]
print("seqread:  IOPS=%.0f bw=%.1fMB/s clat_p99.99=%.3fms" %
      (j['read']['iops'], j['read']['bw']/1024, j['read']['clat_ns']['percentile']['99.990000']/1e6))
PY

echo "===== 3. 真实对象服务：按 URL 读（一次写多次读） ====="
FILER=http://127.0.0.1:8888
printf 'storage-selection-demo-%s\n' "$(date -u +%s)" > "$BASE/data/obj.txt"
echo "PUT（自建路径 luban109/obj.txt）："
curl -s --noproxy '*' -X PUT -T "$BASE/data/obj.txt" -w 'http_code=%{http_code} size=%{size_upload}\n' "$FILER/luban109/obj.txt"
echo "第一次 GET："
curl -s --noproxy '*' -o "$BASE/out/obj-get1.txt" -w 'http_code=%{http_code} size=%{size_download} time=%{time_total}s\n' "$FILER/luban109/obj.txt"
echo "内容：$(cat "$BASE/out/obj-get1.txt")"
echo "第二次 GET（多次读，命中同一 URL）："
curl -s --noproxy '*' -o "$BASE/out/obj-get2.txt" -w 'http_code=%{http_code} size=%{size_download} time=%{time_total}s\n' "$FILER/luban109/obj.txt"
echo "两次内容一致：$(cmp -s "$BASE/out/obj-get1.txt" "$BASE/out/obj-get2.txt" && echo YES || echo NO)"
echo "HEAD 元数据："
curl -s --noproxy '*' -I "$FILER/luban109/obj.txt" | grep -iE 'HTTP/|Content-Length|ETag' | tr -d '\r'

echo "===== 4. 失败路径（真实报错，不删既有内容） ====="
echo "-- A. 不存在的对象 key --"
curl -s --noproxy '*' -o /dev/null -w 'http_code=%{http_code} [curl_rc=%{exitcode}]\n' "$FILER/luban109/no-such-key"
echo "-- B. 对象服务端口未监听 --"
curl -s --noproxy '*' --connect-timeout 2 -o /dev/null -w 'http_code=%{http_code}\n' http://127.0.0.1:1/x 2>&1; echo "[curl_rc=$?]"
echo "-- C. fio 对目录直接写 --"
fio --name=bad --filename="$BASE/data" --rw=write --bs=4k --size=1m --output-format=json >/dev/null 2>"$BASE/out/fio-bad.err"; echo "[rc=$?] $(grep -o 'Is a directory\|No such file\|fio:.*' "$BASE/out/fio-bad.err" | head -1)"

echo "===== 5. 可退：改自建对象内容并验证 URL 不变，保留远端对象供复核 ====="
printf 'rollback-marker-%s\n' "$(date -u +%s)" > "$BASE/data/obj-v2.txt"
curl -s --noproxy '*' -X PUT -T "$BASE/data/obj-v2.txt" -w 'put-v2 http_code=%{http_code}\n' "$FILER/luban109/obj.txt"
echo "回读 v2：$(curl -s --noproxy '*' "$FILER/luban109/obj.txt")"
echo "原 v1 文件本地保留在 $BASE/data/obj.txt（未删除远端任何对象）"
echo "===== DONE ====="
