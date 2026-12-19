#!/usr/bin/env bash
set -x
docker run --rm -v luban648-gomod:/go/pkg/mod -v luban648-gocache:/root/.cache/go-build -v /root/luban648/64.8-agent-harness/prod:/app -w /app golang:1.27.1-bookworm bash -c '
rm -rf /tmp/ws && cp -r /app/workspace /tmp/ws
go build -o /tmp/mcp-server ./cmd/server && go build -o /tmp/harness ./cmd/harness && echo BUILD_OK
echo ====NORMAL====
MCP_SERVER=/tmp/mcp-server WORKSPACE_ROOT=/tmp/ws timeout 60 /tmp/harness -case normal; echo RC=$?
echo ====LS====
ls -la /tmp/ws; cat /tmp/ws/fix_notes.md 2>/dev/null; echo
echo ====SANDBOX====
MCP_SERVER=/tmp/mcp-server WORKSPACE_ROOT=/tmp/ws timeout 60 /tmp/harness -case sandbox; echo RC=$?
echo ====SCHEMA====
MCP_SERVER=/tmp/mcp-server WORKSPACE_ROOT=/tmp/ws timeout 60 /tmp/harness -case schema; echo RC=$?
echo ====TIMEOUT====
SHELL_TIMEOUT_MS=1000 MCP_SERVER=/tmp/mcp-server WORKSPACE_ROOT=/tmp/ws timeout 60 /tmp/harness -case timeout; echo RC=$?
echo ====READONLY====
READONLY=1 MCP_SERVER=/tmp/mcp-server WORKSPACE_ROOT=/tmp/ws timeout 60 /tmp/harness -case normal; echo RC=$?
'