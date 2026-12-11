#!/usr/bin/env bash
# 43.4 原理版：一个进程内的消费组协调者，不依赖任何中间件。
# 六秒内跑完 40 秒的虚拟时间，输出与正文手算一一对应。
set -euo pipefail
cd "$(dirname "$0")"
GOFLAGS=-mod=mod go run ./principle
