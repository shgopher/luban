#!/bin/bash
# 拆掉整套环境。
set -euo pipefail
cd "$(dirname "$0")"
docker compose down -v
rm -rf conf
