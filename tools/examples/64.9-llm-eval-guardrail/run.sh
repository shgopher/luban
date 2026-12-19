#!/usr/bin/env bash
# 64.9 大模型评测与护栏：原理版 + 生产版一键复现（只需 Docker）
# 只创建临时容器；不碰机器上其它容器。运行前把 WORK 设成可删目录。
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
WORK="${WORK:-/tmp/luban649-work}"
RAW="$ROOT/raw"
GO_IMAGE="golang:1.27.1-bookworm"
NODE_IMAGE="node:22-bookworm-slim"
PF_BIN="/work/tool/node_modules/.bin/promptfoo"

mkdir -p "$WORK/pfconfig" "$RAW"

# ---------- 1. 原理版：三段 Go 程序，不依赖任何服务 ----------
{
  echo "\$ docker run --rm -v principle:/work -w /work $GO_IMAGE bash -c 'go version; for d in passk judge guardrail; do (cd \$d && go run main.go); done'"
  docker run --rm -v "$ROOT/principle":/work -w /work "$GO_IMAGE" bash -c '
    go version
    for d in passk judge guardrail; do
      echo
      echo "---- $d"
      (cd "$d" && go run main.go)
    done'
} 2>&1 | tee "$RAW/principle-raw.txt"

# ---------- 2. 生产版依赖：钉死 promptfoo 0.128.0 到 $WORK/tool ----------
if [ ! -x "$WORK/tool/node_modules/.bin/promptfoo" ]; then
  echo "installing promptfoo@0.128.0 into $WORK/tool (约 700MB，1 核机器约 18 分钟)..."
  docker run --rm -v "$WORK":/work -w /work "$NODE_IMAGE" bash -c \
    "npm install --prefix /work/tool promptfoo@0.128.0 --ignore-scripts --no-audit --no-fund >/dev/null && /work/tool/node_modules/.bin/promptfoo --version"
fi

run_pf() {
  local cfg="$1" out="$2"
  {
    echo "\$ promptfoo eval -c $cfg --no-cache --no-progress-bar"
    docker run --rm -v "$WORK":/work -v "$ROOT/prod":/app -w /app \
      -e PROMPTFOO_CONFIG_DIR=/work/pfconfig \
      -e PROMPTFOO_DISABLE_TELEMETRY=1 -e PROMPTFOO_DISABLE_UPDATE=1 -e NO_COLOR=1 \
      "$NODE_IMAGE" bash -c \
      "timeout 60 $PF_BIN eval -c $cfg --no-cache --no-progress-bar; echo EXIT=\$?"
  } 2>&1 | tee "$out"
}

# ---------- 3. 生产版：正常路径、两条失败路径、修复与回退复跑 ----------
echo
echo "### 3.1 正常路径：2 个用例全过，exit 0"
run_pf promptfooconfig.yaml "$RAW/prod-main.txt"

echo
echo "### 3.2 失败路径一：断言被改坏，回归门禁 exit 100"
run_pf promptfooconfig.broken.yaml "$RAW/prod-fail-assert.txt"

echo
echo "### 3.3 失败路径二：输出护栏断言拦住 11 位手机号，exit 100"
run_pf promptfooconfig.guardrail-leak.yaml "$RAW/prod-fail-guardrail.txt"

echo
echo "### 3.4 可退 / 修复：换成脱敏 provider，同一条护栏断言恢复通过，exit 0"
run_pf promptfooconfig.guardrail-fixed.yaml "$RAW/prod-guardrail-fixed.txt"

echo
echo "### 3.5 回退上一版评测配置后复跑，恢复 exit 0"
run_pf promptfooconfig.yaml "$RAW/prod-rollback.txt"

echo "done. 用 ./teardown.sh 清理 $WORK"