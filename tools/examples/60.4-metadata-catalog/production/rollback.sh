#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
source ./env.sh

./load.sh data/datasets.csv data/columns.csv data/tasks.csv data/edges.csv data/column_edges.csv
echo "=== 回退后报告 ==="
./report.sh
echo "=== 回退后门禁 ==="
./gate.sh