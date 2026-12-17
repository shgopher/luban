#!/usr/bin/env bash
# 15.7 生产版：复现数据竞争、漏报边界与 -race 开销。
# 只在当前目录编译临时二进制到 /tmp，跑完清理；不修改任何已有文件。
set -u
cd "$(dirname "$0")"
export PATH=/opt/homebrew/bin:$PATH
OUT="${1:-../raw/prod-local.txt}"

{
  echo "=== env ==="
  go version
  uname -srm

  echo
  echo "=== 1) counter（无 -race）：1000 goroutine x 1000 次 ++，无同步 ==="
  go run ./counter

  echo
  echo "=== 2) racepair：G1 写 x，G2 读 x，中间没有同步；go run -race ==="
  go run -race ./racepair 2>&1
  echo "(go run 把子进程退出码 66 包成 exit status 66，并返回非零)"

  echo
  echo "=== 3) counter 加 -race：结果仍丢更新，并报 2 条 data race ==="
  go run -race ./counter 2>&1 | tail -4

  echo
  echo "=== 4) maprace：并发写 map，运行时 fatal error，recover 拦不住 ==="
  go run ./maprace 2>&1 | head -8

  echo
  echo "=== 5) 失败路径：交叉编译且 CGO_ENABLED=0 时开 -race ==="
  GOOS=linux CGO_ENABLED=0 go build -race -o /tmp/racedemo-linux ./racepair 2>&1
  echo "exit=$?"

  echo
  echo "=== 6) 开销：go test -bench . -benchmem -benchtime=500ms -count=3 ./bench ==="
  go test -bench . -benchmem -benchtime=500ms -count=3 ./bench
  echo
  echo "=== 6b) 同一个 bench 加 -race ==="
  go test -race -bench . -benchmem -benchtime=500ms -count=3 ./bench

  echo
  echo "=== 7) 峰值内存：/usr/bin/time -l 跑 counter（普通 vs -race）==="
  go build -o /tmp/racedemo-counter ./counter
  go build -race -o /tmp/racedemo-counter-race ./counter
  echo "-- plain"
  /usr/bin/time -l /tmp/racedemo-counter 2>&1 | egrep "counter =|real|maximum resident" | head -3
  echo "-- race"
  /usr/bin/time -l /tmp/racedemo-counter-race 2>&1 | egrep "counter =|real|maximum resident|Found" | head -4

  rm -f /tmp/racedemo-counter /tmp/racedemo-counter-race /tmp/racedemo-linux
} > "$OUT" 2>&1
echo "wrote $OUT"