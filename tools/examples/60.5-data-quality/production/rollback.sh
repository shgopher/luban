#!/usr/bin/env bash
# 用法：./rollback.sh —— 把 published/current.csv 恢复成上一版 prev.csv
set -euo pipefail
cd "$(dirname "$0")"
docker run --rm \
  -v "$PWD/..":/work \
  -e PYTHONPATH=/work/pylibs \
  -w /work/production \
  python:3.11-slim \
  python quality_gate.py --rollback
