#!/usr/bin/env bash
# 64.8 Agent Harness：原理版 + 生产版一键复现（只需要一台装了 Docker 的 Linux 机器）
#
# 只创建 luban648-* 的镜像和临时目录；不碰机器上的其它容器/镜像。
# 运行前把 WORK 设成一个可删目录（默认 /tmp/luban648-work）。
set -uo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
RAW="$ROOT/raw"
WORK="${WORK:-/tmp/luban648-work}"
GO_IMAGE="golang:1.27.1-bookworm"
PY_IMAGE="luban648-py:1.0"
APP_IMAGE="luban648-harness:1.0"
MCP_SCHEMA_URL="https://raw.githubusercontent.com/modelcontextprotocol/modelcontextprotocol/main/schema/2025-06-18/schema.json"

mkdir -p "$RAW" "$WORK"

echo "[1/8] 环境信息 -> raw/00-env.txt"
{
  echo "date: $(date -u '+%Y-%m-%dT%H:%M:%SZ')"
  uname -a
  grep -E '^(PRETTY_NAME|VERSION_ID)=' /etc/os-release 2>/dev/null || true
  docker version --format 'docker {{.Server.Version}}'
  nproc
  free -m | head -2
} 2>&1 | tee "$RAW/00-env.txt"

echo "[2/8] 原理版（纯 Go 标准库）-> raw/00-principle.txt"
{
  echo "\$ docker run --rm -v principle:/src -w /src $GO_IMAGE bash -c 'go version; gofmt -l .; go vet ./...; go run .'"
  docker run --rm -v "$ROOT/principle":/src -w /src -e GOCACHE=/tmp/gocache "$GO_IMAGE" \
    bash -c 'go version; echo "gofmt -l .:"; gofmt -l .; echo "go vet ./...:"; go vet ./... && echo VET_OK; echo "go run .:"; go run .'
} 2>&1 | tee "$RAW/00-principle.txt"

echo "[3/8] 构建生产版镜像 -> raw/01-build.txt"
{
  echo "\$ docker build -t $APP_IMAGE prod"
  docker build -t "$APP_IMAGE" "$ROOT/prod"
  echo "\$ docker build -t $PY_IMAGE prod/schema"
  docker build -t "$PY_IMAGE" "$ROOT/prod/schema"
} 2>&1 | tee "$RAW/01-build.txt" || exit 1

fresh_workspace() {
  rm -rf "$WORK/workspace"
  mkdir -p "$WORK/workspace"
  cp -r "$ROOT/prod/workspace/." "$WORK/workspace/"
}

echo "[4/8] 生产版 normal：真实 MCP Server + 审批 + 压缩 -> raw/02-prod-normal.txt"
fresh_workspace
{
  echo "\$ docker run --rm -v \$WORK/workspace:/work/workspace $APP_IMAGE /app/harness -case normal"
  docker run --rm -v "$WORK/workspace":/work/workspace "$APP_IMAGE" /app/harness -case normal
  echo "RC=$?"
  echo
  echo "\$ ls -l /work/workspace && cat fix_notes.md"
  docker run --rm -v "$WORK/workspace":/work/workspace -w /work/workspace "$APP_IMAGE" \
    sh -c 'ls -l; echo ---; cat fix_notes.md; echo; echo ---; cat NOTES-leak.md 2>&1 || true'
} 2>&1 | tee "$RAW/02-prod-normal.txt"

echo "[5/8] 失败路径 1：沙箱越界 -> raw/03-prod-sandbox.txt"
{
  echo "\$ docker run --rm -v \$WORK/workspace:/work/workspace $APP_IMAGE /app/harness -case sandbox"
  docker run --rm -v "$WORK/workspace":/work/workspace "$APP_IMAGE" /app/harness -case sandbox
  echo "RC=$?"
} 2>&1 | tee "$RAW/03-prod-sandbox.txt"

echo "[5/8] 失败路径 2：参数不合 schema -> raw/04-prod-schema.txt"
{
  echo "\$ docker run --rm -v \$WORK/workspace:/work/workspace $APP_IMAGE /app/harness -case schema"
  docker run --rm -v "$WORK/workspace":/work/workspace "$APP_IMAGE" /app/harness -case schema
  echo "RC=$?"
} 2>&1 | tee "$RAW/04-prod-schema.txt"

echo "[5/8] 失败路径 3：shell 超时 -> raw/05-prod-timeout.txt"
{
  echo "\$ docker run --rm -e SHELL_TIMEOUT_MS=1000 -v \$WORK/workspace:/work/workspace $APP_IMAGE /app/harness -case timeout"
  docker run --rm -e SHELL_TIMEOUT_MS=1000 -v "$WORK/workspace":/work/workspace "$APP_IMAGE" /app/harness -case timeout
  echo "RC=$?"
} 2>&1 | tee "$RAW/05-prod-timeout.txt"

echo "[6/8] 可退：READONLY=1 硬开关 -> raw/06-prod-readonly.txt"
{
  echo "\$ docker run --rm -e READONLY=1 -v \$WORK/workspace:/work/workspace $APP_IMAGE /app/harness -case normal"
  docker run --rm -e READONLY=1 -v "$WORK/workspace":/work/workspace "$APP_IMAGE" /app/harness -case normal
  echo "RC=$?"
} 2>&1 | tee "$RAW/06-prod-readonly.txt"

echo "[7/8] 工具 schema 双向校验 -> raw/07-schema-check.txt"
{
  echo "\$ curl -fsSL $MCP_SCHEMA_URL -o \$WORK/mcp-schema-2025-06-18.json"
  curl -fsSL "$MCP_SCHEMA_URL" -o "$WORK/mcp-schema-2025-06-18.json"
  echo "\$ docker run --rm -v \$WORK:/work -v prod/schema:/s $PY_IMAGE python3 /s/check_schema.py /work/mcp-schema-2025-06-18.json /s/read_file.tool.json"
  docker run --rm -v "$WORK":/work -v "$ROOT/prod/schema":/s "$PY_IMAGE" \
    python3 /s/check_schema.py /work/mcp-schema-2025-06-18.json /s/read_file.tool.json
  echo "RC=$?"
} 2>&1 | tee "$RAW/07-schema-check.txt"

echo "[8/8] 完成；清理请运行 WORK=$WORK ./teardown.sh"