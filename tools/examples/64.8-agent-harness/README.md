# 64.8 Agent Harness 示例区

对应正文：[64.8 Agent Harness：工具、上下文、沙箱](../../v2/L4-组件与技术/64-机器学习系统/64.8-Agent-Harness.md)

这里放本节两层演示的完整代码、Dockerfile、schema 与原始回显。正文只贴关键片段，完整实现以本目录为准。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/main.go`、`principle/go.mod` | 原理版：137 行纯 Go 标准库 Harness（内存工具、审批门、token 预算与压缩、轨迹），`go run .` 直接跑 |
| `prod/cmd/server/main.go` | 生产版：真实 MCP Server（stdio），用官方 Go SDK `github.com/modelcontextprotocol/go-sdk v1.9.1` 的 `mcp.AddTool` 注册 `search_docs` / `read_file` / `write_note` / `run_shell` |
| `prod/cmd/harness/main.go` | 生产版：MCP 客户端 Harness，本地权限门（read 直放行、write 要审批、未登记按 write）、预算 300、compaction、轨迹；`-case normal\|sandbox\|schema\|timeout` |
| `prod/workspace/` | 工作区样例：`feature_store.md`（800 字节）、`docs/point-in-time.md` |
| `prod/schema/` | 手写 MCP `Tool` 对象 `read_file.tool.json` 与 `check_schema.py`（jsonschema 4.26.0 双向校验） |
| `prod/Dockerfile` | `FROM golang:1.27.1-bookworm`，编出 `/app/mcp-server` 与 `/app/harness` |
| `run.sh` | 一键复现 8 步（环境、原理版、构建、normal、3 条失败路径、只读回退、schema 校验），回显写入 `raw/` |
| `teardown.sh` | 删掉本轮创建的镜像、临时工作目录与调试期留下的 Go 缓存卷，并打印残留检查 |
| `raw/` | 远程 Ubuntu 24.04.1 实跑的原始回显（`00-env` … `09-remote-cleanup`） |

## 跑法

前置：一台装了 Docker 的 Linux 机器（本次实测：Ubuntu 24.04.1，1 核 1968 MB，Docker 29.10.2，Go 镜像 `golang:1.27.1-bookworm`），能拉 `python:3.11-slim` 与一次 MCP 官方 schema（`raw.githubusercontent.com`）。`WORK` 默认 `/tmp/luban648-work`，可改成任何可删目录。

```bash
cd tools/examples/64.8-agent-harness
WORK=/tmp/luban648-work bash run.sh      # 约 2 分钟，回显写入 raw/
WORK=/tmp/luban648-work bash teardown.sh # 清理
```

单独跑原理版或生产版：

```bash
cd principle && gofmt -l . && go vet ./... && go run .
docker build -t luban648-harness:1.0 prod
docker run --rm -v /tmp/luban648-work/workspace:/work/workspace luban648-harness:1.0 /app/harness -case normal
docker run --rm -e SHELL_TIMEOUT_MS=1000 -v /tmp/luban648-work/workspace:/work/workspace luban648-harness:1.0 /app/harness -case timeout
docker run --rm -e READONLY=1 -v /tmp/luban648-work/workspace:/work/workspace luban648-harness:1.0 /app/harness -case normal
```

## 真实输出（摘要）

- 原理版 `raw/00-principle.txt`：`steps=5 tool_calls=4 denied=1 compactions=2 final_tokens=87`；上下文 46 → 144 → 348 →(compact) 276 → 289 → 304 →(compact) 87。
- 生产版 normal `raw/02-prod-normal.txt`：`[init] server=luban648-tools 1.0.0 protocol=2026-07-28`；`steps=5 tool_calls=4 denied=1 compactions=2 final_tokens=83`；`fix_notes.md` 115 字节，`NOTES-leak.md` 不存在。
- 失败路径 1 `raw/03-prod-sandbox.txt`：`../../etc/passwd` 与 `/etc/passwd` 都回 `TOOL_ERROR: ERROR: path escapes workspace root`；`docs/../feature_store.md` 放行。
- 失败路径 2 `raw/04-prod-schema.txt`：缺 `path` → `required: missing properties: ["path"]`；`path:123` → `type: 123 has type "integer", want "string"`；`limit:5000` → `ERROR: limit must be between 1 and 2000, got 5000`。
- 失败路径 3 `raw/05-prod-timeout.txt`（`SHELL_TIMEOUT_MS=1000`）：`sleep 5` → `TOOL_ERROR: TIMEOUT: command exceeded 1s and was killed; output so far: ""`；`echo sandbox-ok` → `sandbox-ok`。
- 可退 `raw/06-prod-readonly.txt`（`READONLY=1`）：第 4 步已审批写操作仍被拒 `TOOL_ERROR: DENIED: server is read-only (READONLY=1); write_note is disabled`；`final_tokens=95`。
- schema 双向校验 `raw/07-schema-check.txt`：Tool 对 MCP 2025-06-18 通过、inputSchema 2020-12 元校验通过；`path:123` / `limit:0` / `limit:2001` / `{}` 各自报错；`input_schema` 直接当 MCP Tool → `'inputSchema' is a required property`。

## 浮动说明

- `protocol=2026-07-28` 是 `go-sdk v1.9.1` 与服务端协商出的协议版本；升级 SDK 后这一行会变。
- `inputSchema` 由 SDK 从结构体生成，**不含** `minimum`/`maximum`（`jsonschema` 标签只进 `description`），范围校验靠 handler 兜底；手写 `read_file.tool.json` 才带范围。
- 生产版 `final_tokens=83` 比原理版 87 少 4：压到只剩 system+summary+最近结果后，`wrote 115 bytes to fix_notes.md`（31 字节→7+4=11）比 `ok: go test ./features/... -> all tests passed`（46 字节→11+4=15）少 4。
- 时间戳、内存、目录 `ls` 的日期都会随机器与运行时刻变化；`/tmp/luban648-work` 里 `fix_notes.md` 的 115 字节是固定输入，不变。
- 远程机器 1 核，首次 `docker build`（拉 `golang:1.27.1-bookworm`）耗时随网络与负载浮动；`run.sh` 里的 `curl` 需要外网。