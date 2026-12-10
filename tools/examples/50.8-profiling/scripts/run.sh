#!/usr/bin/env bash
# 50.8 持续剖析实验：从「采一次」到「按版本 diff」的完整复现。
#
# 前置：Docker（grafana/pyroscope:1.11.0）、Go 1.27+、python3。
# 产物全部落在 .cache/，正文引用的每个数字都能在这里找到原始文件。
#
# 用法：
#   bash scripts/run.sh           # 全流程，约 6 分钟
#   bash scripts/run.sh core      # 只跑 v1/v2 差分与等待分析，约 4 分钟
#   bash scripts/run.sh failure   # 只跑失败路径与开销，约 3 分钟（需先跑过 core）
set -euo pipefail
cd "$(dirname "$0")/.."

export GOMODCACHE=$PWD/.cache/gomodcache
export GOCACHE=$PWD/.cache/gobuild
mkdir -p .cache

MODE=${1:-full}
ADDR=127.0.0.1:9500
PYRO=http://127.0.0.1:4040
PYRO_IMG=grafana/pyroscope:1.11.0

now_ms() { python3 -c 'import time;print(int(time.time()*1000))'; }
wait_http() { # url, seconds
  for _ in $(seq 1 "$2"); do
    if curl -sf -o /dev/null "$1"; then return 0; fi
    sleep 1
  done
  echo "timeout waiting for $1" >&2
  return 1
}

# 只按端口杀，避免误伤同仓库其它示例的服务
cleanup() { lsof -ti tcp:9500 2>/dev/null | xargs -r kill -9 2>/dev/null || true; }
trap cleanup EXIT

echo "== 0. 启动 Pyroscope $PYRO_IMG"
if ! curl -sf -o /dev/null "$PYRO"; then
  docker rm -f luban508-pyro >/dev/null 2>&1 || true
  docker run -d --rm --name luban508-pyro -p 4040:4040 "$PYRO_IMG" >/dev/null
  wait_http "$PYRO" 60
fi
docker inspect -f 'pyroscope {{.Config.Image}} up' luban508-pyro 2>/dev/null || true

echo "== 1. 编译"
go build -o .cache/service ./service
go build -o .cache/loadgen ./loadgen
go build -o .cache/offcpu ./principle/offcpu

# 只跑失败路径与开销时，不需要前面的采集
if [ "$MODE" = "failure" ]; then
  bash scripts/failures.sh
  exit 0
fi

echo
echo "== 2. 原理版：采样误差"
go run ./principle/sampling | tee .cache/sampling.out

echo
echo "== 3. 原理版：CPU 不高但很慢"
./.cache/offcpu
echo "-- CPU profile（只看在 CPU 上跑的）"
go tool pprof -top -nodecount=6 .cache/offcpu-cpu.pprof 2>/dev/null | tail -8
echo "-- block profile（等待）"
go tool pprof -top -nodecount=6 .cache/offcpu-block.pprof 2>/dev/null | tail -8

echo
echo "== 4. 生产版：v1 与 v2 的持续剖析"
run_phase() { # version, extra_env, secs, load_conc
  local ver=$1 envs=$2 secs=$3 conc=$4
  local s e
  s=$(now_ms)
  eval "VERSION=$ver ADDR=$ADDR $envs ./.cache/service > .cache/service-$ver.log 2>&1 &"
  local pid=$!
  sleep 2
  ./.cache/loadgen -secs "$secs" -conc "$conc" > ".cache/load-$ver.log" 2>&1
  curl -s "http://$ADDR/stats" > ".cache/stats-$ver.json"
  kill "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
  lsof -ti tcp:9500 2>/dev/null | xargs -r kill -9 2>/dev/null || true
  e=$(now_ms)
  echo "$s $e" > ".cache/window-$ver"
  echo "phase $ver: $(cat ".cache/stats-$ver.json")"
}

run_phase v1 "" 65 8
sleep 15
read -r S E < .cache/window-v1
python3 scripts/fetch_profile.py 'process_cpu:cpu:nanoseconds:cpu:nanoseconds' \
  '{service_name="checkout",version="v1"}' "$S" "$E" .cache/v1-cpu.pprof
go tool pprof -top -nodecount=8 .cache/v1-cpu.pprof 2>/dev/null | tail -12

run_phase v2 "HOT=1" 65 8
sleep 15
read -r S2 E2 < .cache/window-v2
python3 scripts/fetch_profile.py 'process_cpu:cpu:nanoseconds:cpu:nanoseconds' \
  '{service_name="checkout",version="v2"}' "$S2" "$E2" .cache/v2-cpu.pprof
go tool pprof -top -nodecount=8 .cache/v2-cpu.pprof 2>/dev/null | tail -12

echo
echo "== 5. 差分：发布引入了什么"
go tool pprof -top -nodecount=10 -diff_base=.cache/v1-cpu.pprof .cache/v2-cpu.pprof 2>/dev/null | tail -16 | tee .cache/diff-v1-v2.out

echo
echo "== 6. CPU 不高但很慢：block profile 抓等待"
run_wait_phase() {
  local ver=$1 envs=$2
  local s e
  s=$(now_ms)
  eval "VERSION=$ver ADDR=$ADDR $envs ./.cache/service > .cache/service-$ver.log 2>&1 &"
  local pid=$!
  sleep 2
  curl -s "http://$ADDR/admin/wait?ms=200" >/dev/null
  ./.cache/loadgen -secs 40 -conc 4 > ".cache/load-$ver.log" 2>&1
  curl -s "http://$ADDR/stats" > ".cache/stats-$ver.json"
  kill "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
  lsof -ti tcp:9500 2>/dev/null | xargs -r kill -9 2>/dev/null || true
  e=$(now_ms)
  echo "$s $e" > ".cache/window-$ver"
}
run_wait_phase v2-wait ""
sleep 15
read -r WS WE < .cache/window-v2-wait
python3 scripts/fetch_profile.py 'block:delay:nanoseconds:contentions:count' \
  '{service_name="checkout",version="v2-wait"}' "$WS" "$WE" .cache/wait-block.pprof
python3 scripts/fetch_profile.py 'process_cpu:cpu:nanoseconds:cpu:nanoseconds' \
  '{service_name="checkout",version="v2-wait"}' "$WS" "$WE" .cache/wait-cpu.pprof
echo "-- 等待时长（全量，包含 SDK 自己的阻塞：这是坑）"
go tool pprof -top -nodecount=6 .cache/wait-block.pprof 2>/dev/null | tail -9
echo "-- 只看业务 handler 的等待"
go tool pprof -top -nodecount=6 -focus='main.orderHandler' .cache/wait-block.pprof 2>/dev/null | tail -9
echo "-- 同一时间的 CPU profile：几乎看不到等待"
go tool pprof -top -nodecount=6 .cache/wait-cpu.pprof 2>/dev/null | tail -9

if [ "$MODE" = "core" ]; then
  echo "== core 模式结束"
  exit 0
fi

echo

bash scripts/failures.sh

echo
echo "== 完成。产物在 .cache/；Pyroscope 仍在 4040 上运行（docker rm -f luban508-pyro 可停）"
