# 73.4 前后端契约与协作：示例与原始回显

对应正文：[73.4 前后端契约与协作](../../../v2/L4-组件与技术/73-前端与客户端架构/73.4-前后端契约与协作.md)。

本目录的每个数字都能重跑；`production/raw/` 里是远程 Ubuntu 服务器 Docker 里跑出来的**原始回显**（2026-12-18）。

| 路径 | 是什么 | 支撑正文哪一段 |
|---|---|---|
| `principle/fields/main.go` | 五种 wire 形态（缺失 / null / `""` / `0` / `[]`）在 Go 里的解码结果 | 字段语义 |
| `principle/semantics/main.go` | int64 的 `,string` 标签、`time.Time` 只吃 RFC 3339、未知字段严格/宽容解码 | 数字、时间、宽容读取 |
| `principle/paging/main.go` | 20 条 / 每页 5 条，offset vs cursor 在插入/删除后的重复与跳过 | 分页 |
| `principle/js/precision.mjs` | JS `number` 超过 `2^53-1` 静默改值、BigInt 序列化抛错 | 数字 |
| `principle/js/time.mjs` | 带偏移 / `Z` / 无偏移 / 秒号在 `TZ=UTC` 与 `TZ=Asia/Shanghai` 下的解析 | 时间 |
| `principle/js/errors.mjs` | status + code 分类与兜底分支 | 错误码 |
| `production/openapi/v1.json` | 基线契约：3 条路径、3 个 schema | 生产版 |
| `production/openapi/v2-breaking.json` | 7 类破坏性变更的变体 | 生产版 |
| `production/openapi/v2-compatible.json` | 只做增量演进的变体（枚举新增 / 可选字段 / `int32→int64` / 新路径） | 生产版 |
| `production/orval/` | orval 8.54.0 配置、TS 7.1.2 类型漂移用例与两个验证脚本 | 生产版 |
| `production/proto/` + `production/run-buf.sh` | proto v1/v2 与 `buf breaking` 验证 | 生产版 |
| `production/detector/` | 自写的 OpenAPI 破坏性变更检测器（Go，无第三方依赖） | 生产版 |
| `production/raw/` | 上面全部实验的原始输出 | 全文数字出处 |

## 环境（都在远程 Docker 里跑）

- 宿主机：Ubuntu（`Linux 6.8.0-48-generic x86_64`），Docker 29.10.2。
- Go：镜像 `golang:1.27.1-bookworm`，`go1.27.1 linux/amd64`。
- Node：镜像 `node:22-bookworm-slim`，`v22.24.0` / npm `10.9.9`。
- buf：镜像 `bufbuild/buf:1.76.0`，`1.76.0`。
- npm 包：`orval@8.54.0`、`typescript@7.1.2`（`package.json` 钉死）。
- oasdiff：`go install github.com/oasdiff/oasdiff@v1.46.0` 编译，`oasdiff version 1.46.0`。

## 跑法

原理版（零第三方依赖）：

```bash
# Go 侧（在 principle 目录）
docker run --rm -v "$PWD":/src -w /src golang:1.27.1-bookworm bash -c \
  'go run ./fields && go run ./semantics && go run ./paging'

# JS 侧（在 principle/js 目录）；两个 TZ 各跑一次
docker run --rm -v "$PWD":/src -w /src node:22-bookworm-slim bash -c \
  'node precision.mjs; TZ=UTC node time.mjs; TZ=Asia/Shanghai node time.mjs; node errors.mjs'
```

生产版：

```bash
cd production

# 1) orval 重生成确定性 + 改 spec 后 diff 门禁
docker run --rm -v "$PWD":/src -w /src/orval node:22-bookworm-slim bash verify-orval.sh

# 2) tsc 验证类型漂移 / 枚举收窄 / 枚举新增
docker run --rm -v "$PWD":/src -w /src/orval node:22-bookworm-slim bash verify-tsc.sh

# 3) buf breaking（proto 字段类型 int64 -> string）
docker run --rm --entrypoint sh -v "$PWD":/src -w /src bufbuild/buf:1.76.0 /src/run-buf.sh

# 4) 自写检测器
docker run --rm -v "$PWD":/src -w /src/detector golang:1.27.1-bookworm bash -c \
  'go run . ../openapi/v1.json ../openapi/v2-breaking.json; echo EXIT=$?; \
   go run . ../openapi/v1.json ../openapi/v2-compatible.json; echo EXIT=$?'

# 5) oasdiff 1.46.0（需联网 go install；跑完可删 /tmp/bin）
docker run --rm -v "$PWD":/src -w /src golang:1.27.1-bookworm bash -c \
  'export GOBIN=/tmp/bin GOPATH=/tmp/gopath; go install github.com/oasdiff/oasdiff@v1.46.0 && \
   /tmp/bin/oasdiff breaking openapi/v1.json openapi/v2-breaking.json'
```

## 真实输出放在哪

| 文件 | 内容 |
|---|---|
| [`production/raw/principle-go.txt`](production/raw/principle-go.txt) | Go 三个原理程序 + `go vet` / `gofmt` 结果 |
| [`production/raw/principle-js.txt`](production/raw/principle-js.txt) | Node 三个 JS 程序（含两个 TZ） |
| [`production/raw/orval.txt`](production/raw/orval.txt) | 生成文件清单、8 个文件 sha256、两次生成 diff rc=0、改 spec 后 diff rc=1、生成的 `Order` 类型 |
| [`production/raw/tsc.txt`](production/raw/tsc.txt) | `tsc 7.1.2`：基线 rc=0；`TS2551` / `TS2367` / `TS2322` 三条报错 |
| [`production/raw/buf.txt`](production/raw/buf.txt) | `buf breaking` 报字段类型变更，`BUF_EXIT=100` |
| [`production/raw/detector.txt`](production/raw/detector.txt) | 破坏版 7 条破坏级 + 1 条提示；兼容版 0 破坏级 + 1 警告 + 2 提示 |
| [`production/raw/oasdiff.txt`](production/raw/oasdiff.txt) | oasdiff 1.46.0：破坏版 `10 changes: 9 error, 1 warning`；兼容版 `4 changes: 4 error` |

## 浮动说明

- `npm install` 和 `go install oasdiff` 需要联网；版本已在 `package.json` 与命令里钉死，换版本后 sha256、错误行号、oasdiff 计数可能漂。
- `oasdiff` 会把 `int32→int64` 的 `format` 变化和响应枚举新增都判成 error；这是 1.46.0 规则库的取舍，正文按实测结果写，不当作通用标准。
- Node 版本只看主版本行为（v22.24.0 实测）；`new Date("...")` 无偏移解析依赖 `TZ`，正文用两个 TZ 对照说明，不绑定某一台机器。