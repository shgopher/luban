#!/usr/bin/env bash
# 50.8 的失败路径与开销实验（run.sh 会调用；也可单独跑）。
set -euo pipefail
cd "$(dirname "$0")/.."
export GOMODCACHE=$PWD/.cache/gomodcache
export GOCACHE=$PWD/.cache/gobuild
mkdir -p .cache
ADDR=127.0.0.1:9500

# 单独运行本脚本时也保证二进制存在
[ -x .cache/service ] || go build -o .cache/service ./service
[ -x .cache/loadgen ] || go build -o .cache/loadgen ./loadgen

now_ms() { python3 -c 'import time;print(int(time.time()*1000))'; }
kill_svc() { lsof -ti tcp:9500 2>/dev/null | xargs -r kill -9 2>/dev/null || true; }

echo "== 7. 失败路径 A：剖析后端不可达"
(VERSION=v-dead ADDR=$ADDR PYROSCOPE_ADDR=http://127.0.0.1:4999 ./.cache/service > .cache/service-dead.log 2>&1 &)
sleep 2
curl -s "http://$ADDR/order" >/dev/null && echo "业务请求仍然成功"
sleep 20
curl -s "http://$ADDR/stats"; echo
echo "上传失败日志条数: $(grep -c 'ERROR' .cache/service-dead.log || true)"
grep 'ERROR' .cache/service-dead.log | head -1 | cut -c1-160 || true
kill_svc

echo
echo "== 8. 失败路径 B：block 采样默认关闭（BLOCK_RATE=0）"
S=$(now_ms)
(VERSION=v-noblock BLOCK_RATE=0 ADDR=$ADDR ./.cache/service > .cache/service-noblock.log 2>&1 &)
sleep 2
curl -s "http://$ADDR/admin/wait?ms=200" >/dev/null
./.cache/loadgen -secs 25 -conc 4 > .cache/load-noblock.log 2>&1
E=$(now_ms)
kill_svc
sleep 15
python3 scripts/fetch_profile.py 'block:delay:nanoseconds:contentions:count' \
  '{service_name="checkout",version="v-noblock"}' "$S" "$E" .cache/noblock-block.pprof
go tool pprof -top .cache/noblock-block.pprof 2>/dev/null | tail -4

echo
echo "== 9. 失败路径 C：没有 version 标签就查不到"
read -r S E < .cache/window-v1
python3 scripts/fetch_profile.py 'process_cpu:cpu:nanoseconds:cpu:nanoseconds' \
  '{service_name="checkout",version="v9"}' "$S" "$E" .cache/v9-cpu.pprof
go tool pprof -top .cache/v9-cpu.pprof 2>/dev/null | tail -3 || true

echo
echo "== 10. 开销：开/关各 3 轮，每轮 20s"
: > .cache/overhead.txt
for i in 1 2 3; do
  for mode in false true; do
    (VERSION=bench ADDR=$ADDR PROFILE_ENABLED=$mode ./.cache/service > .cache/bench.log 2>&1 &)
    sleep 2
    ./.cache/loadgen -secs 20 -conc 8 > .cache/loadbench.log 2>&1
    echo "round=$i profiling=$mode $(curl -s http://$ADDR/stats)" >> .cache/overhead.txt
    kill_svc
    sleep 1
  done
done
cat .cache/overhead.txt
