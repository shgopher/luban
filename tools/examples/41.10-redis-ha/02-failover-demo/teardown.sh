#!/bin/bash
# 拆掉演示环境：停哨兵、从库、主库，删运行目录
set -euo pipefail
redis-cli -p 26379 shutdown nosave 2>/dev/null || true
redis-cli -p 6411 shutdown nosave 2>/dev/null || true
redis-cli -p 6410 shutdown nosave 2>/dev/null || true
rm -rf /tmp/redis-ha-demo
echo "演示环境已清理"
