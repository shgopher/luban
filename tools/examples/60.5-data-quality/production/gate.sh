#!/usr/bin/env bash
# 用法：DATA=data/orders_dup.csv MODE=warn ./gate.sh
set -uo pipefail
cd "$(dirname "$0")"
DATA="${DATA:-data/orders_ok.csv}"
MODE="${MODE:-block}"
docker run --rm \
  -v "$PWD/..":/work \
  -e PYTHONPATH=/work/pylibs \
  -w /work/production \
  python:3.11-slim \
  python quality_gate.py --data "$DATA" --mode "$MODE" "$@"
