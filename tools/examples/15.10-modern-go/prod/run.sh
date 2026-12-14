#!/bin/sh
# 新时代 Go 编程的最小闭环：本地用 Go 1.27.1 全跑；远程 Go 1.24.5 只跑能跑的部分。
# 用法：./prod/run.sh local  |  ./prod/run.sh remote
set -u
cd "$(dirname "$0")/.." || exit 1
MODE=${1:-local}

echo "# 环境"
if [ "$MODE" = remote ]; then GOTOOLCHAIN=local go version; else go version; fi

echo "# 1 三道门判定器（两端一致）"
(cd principle && GO111MODULE=off go run .)

if [ "$MODE" = remote ]; then
  echo "# 2 Go 1.24.5 不能编译 Go 1.27 模块（版本门控实证）"
  GOTOOLCHAIN=local go run . 2>&1 | head -8
  echo "# 3 Go 1.24.5 没有 goroutineleak profile"
  GO111MODULE=off go run ./leakdemo 2>&1 | head -5
  echo "# 4 Go 1.24.5 没有 WaitGroup.Go"
  printf 'package main\nimport ("fmt";"sync")\nfunc main(){var wg sync.WaitGroup; wg.Go(func(){fmt.Println("x")}); wg.Wait()}\n' > /tmp/luban1510-wg.go
  GO111MODULE=off go run /tmp/luban1510-wg.go 2>&1 | head -5
  exit 0
fi

echo "# 2 现代写法串烧"
go run .

echo "# 3 go fix 版本门控：go 1.21.0 不动三段式 for"
(cd migration && go fix -diff ./... && echo "(go fix -diff 无输出)")

echo "# 4 抬到 go 1.27.1 后给出 diff，随后改回"
(cd migration && go mod edit -go=1.27.1; go fix -diff ./...; go mod edit -go=1.21.0)

echo "# 5 stdversion 门控：用 go1.27 的 CutLast，声明仍是 go 1.21"
(cd migration && go mod edit -go=1.21.0; go test -tags demo_toonew ./... 2>&1 | head -6)

echo "# 6 go vet copylocks（真报错）"
go vet ./prod/copylock 2>&1 | head -6

echo "# 7 go run -race 抓真实数据竞争（只留稳定行）"
go run -race ./prod/race 2>&1 | grep -E 'WARNING: DATA RACE|main\.main\.func|Found 1 data race|^n = ' | head -8

echo "# 8 goroutineleak profile（只留稳定行）"
go run ./leakdemo 2>&1 | grep -E '^=== |^goroutineleak profile|main\.leak\.func1'

echo "# 9 可退：go.mod 回到 go 1.21.0"
head -4 migration/go.mod
