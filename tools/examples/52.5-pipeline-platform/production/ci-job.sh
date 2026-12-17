#!/bin/sh
# ci-job.sh —— 一条 CI job 的完整动作：产出指标 → 合成 report.json → 跑门禁。
# 用法: sh ci-job.sh <rules.json> [--skip-metrics]
# 环境变量 SKIP_GATE=1 时跳过门禁（任务级可退）。
set -u
RULES=${1:-rules.json}
SKIP_METRICS=${2:-}
echo "[1/3] go test 产出覆盖率"
go test ./app -coverprofile=cover.out || exit 1
COV=$(go tool cover -func=cover.out | tail -1 | awk '{gsub("%","",$3); print $3}')
echo "unit.line_coverage=$COV"
echo "[2/3] 合成 report.json（ sonar.blocker 由扫描平台上报，这里固定 0 做演示）"
if [ "$SKIP_METRICS" = "--skip-metrics" ]; then
  printf '{"unit.line_coverage":%s,"diff.coverage":88.0}\n' "$COV" > report.json
  echo "（故意不报 sonar.blocker，演示 MISS）"
else
  printf '{"unit.line_coverage":%s,"sonar.blocker":0,"diff.coverage":88.0}\n' "$COV" > report.json
fi
cat report.json
echo "[3/3] 跑门禁"
if [ "${SKIP_GATE:-0}" = "1" ]; then
  echo "SKIP_GATE=1，跳过门禁（仅演示可退；生产上应配合审批）"
  exit 0
fi
go build -o gate gate.go || exit 2
./gate "$RULES" report.json
exit $?
