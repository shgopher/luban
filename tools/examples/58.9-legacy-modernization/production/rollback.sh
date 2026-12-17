#!/usr/bin/env bash
# 可退：门面切回 v1（100% 旧系统）并 reload，回放 12 条快照确认行为不变。
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
set_edge v1-100-legacy.conf
replay -mode check -target http://luban589-edge:8080 -golden /work/golden.jsonl
