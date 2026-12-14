#!/usr/bin/env bash
# 15.2 生产版：只使用 Go 运行时与 net/http/pprof；所有回显取稳定行，两端可逐字对齐。
# 前置：本机 Go 1.27.1 或远程 Go 1.24.5；端口 6060 空闲；curl --noproxy '*' 绕开本机代理。
set -u
cd "$(dirname "$0")" || exit 1
GO111MODULE=off go build -o goroutine-prod main.go || exit 1

echo '== 观测：5 个 worker 阻塞在 channel 上 =='
./goroutine-prod serve >serve.log 2>&1 &
PID=$!
for _ in $(seq 1 50); do
  curl --noproxy '*' -sf http://127.0.0.1:6060/ready >/dev/null && break
  sleep 0.1
done
echo "before=$(curl --noproxy '*' -s 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=2' | grep -c 'main.worker')"
echo "state=$(curl --noproxy '*' -s 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=2' | grep -B2 'main.worker' | grep -m1 -o '\[[a-z ]*\]')"
curl --noproxy '*' -sf http://127.0.0.1:6060/stop >/dev/null
sleep 0.2
echo "after=$(curl --noproxy '*' -s 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=2' | grep -c 'main.worker')"
curl --noproxy '*' -sf http://127.0.0.1:6060/quit >/dev/null
wait "$PID" 2>/dev/null || true
printf '%s\n' "$(grep -m1 'serve ready' serve.log)"

echo '== 失败路径 1：goroutine 内 panic 无人 recover =='
./goroutine-prod panic >panic.log 2>&1
echo "exit=$?"
grep -m1 -E '^panic: boom' panic.log

echo '== 失败路径 2：递归超过运行时栈上限 =='
./goroutine-prod overflow >overflow.log 2>&1
echo "exit=$?"
grep -m1 -E '^fatal error: stack overflow' overflow.log

echo '== 可退：recover 收住 panic，进程继续 =='
./goroutine-prod recovered >recovered.log 2>&1
echo "exit=$?"
grep -E '^(recovered=boom|process alive=1)' recovered.log
