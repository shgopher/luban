#!/bin/sh
# 单机复刻 Knative containerConcurrency（硬限制）+ queue-proxy 排队。
# CPU 型用 cpuMu 模拟「一个实例只分到一份 CPU」：进来了也要排队用这唯一一份。
set -e
echo "=== IO 型：等待可重叠 ==="
go run . -c 1 -kind io
go run . -c 10 -kind io
echo "=== CPU 型：一份 CPU，计算不重叠 ==="
go run . -c 1 -kind cpu
go run . -c 10 -kind cpu
