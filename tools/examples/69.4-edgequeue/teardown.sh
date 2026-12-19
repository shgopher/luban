#!/usr/bin/env bash
# 清理本轮重跑产物；容器都是 --rm，数据库只在容器 /tmp，宿主机无需删数据。
set -euo pipefail
cd "$(dirname "$0")"
rm -f raw/rerun-principle.txt raw/rerun-prod.txt
echo "已清理 raw/rerun-*.txt；没有常驻容器（docker ps -a 里不应出现本示例创建的容器）。"