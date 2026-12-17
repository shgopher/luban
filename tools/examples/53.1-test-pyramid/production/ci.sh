#!/bin/sh
# 分层 CI：先快后慢，失败即停。把金字塔的「反馈预算」固化成门禁。
# 用法：sh ci.sh            # 全绿跑三层
#      sh ci.sh unit        # 只跑单元层（本地快速自检）
# 依赖：Go 1.24.5（版本钉死见 README），无需任何外部服务。
# timer 在容器内现编译（用 Go 计时，避开 busybox date 不支持 %N 的问题）。
set -e
cd "$(dirname "$0")"

START=$(date +%s)
go build -tags=timertool -o .timer timer.go
TIMER=./.timer

echo "########## 分层 CI 开始 ##########"

echo
echo "=== [单元] go test -tags=unit -count=1 ./... ==="
$TIMER 单元 go test -tags=unit -count=1 ./...

echo
if [ "$1" = "unit" ]; then echo "只跑单元层，跳过其余阶段"; exit 0; fi

echo "=== [集成] go test -tags=integration -count=1 ./... ==="
$TIMER 集成 go test -tags=integration -count=1 ./...

echo
echo "=== [端到端] go test -tags=e2e -count=1 ./... ==="
$TIMER 端到端 go test -tags=e2e -count=1 ./...

END=$(date +%s)
echo
echo "########## 三层全绿，总耗时 $((END - START))s ##########"
