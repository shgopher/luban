# 53.10 示例区：回归测试与缺陷管理——只对新增失败阻断 + 缺陷闭环

对应节：[53.10 回归测试与缺陷管理](../../../../v2/L5-工程效能/53-测试与质量保障/53.10-回归测试与缺陷管理.md)

## 这套示例证明什么

1. **原理版**（`principle/main.go`，标准库、20–40 行）：把「上一次结果」和「本次结果」两份结果表对比，只对**新增失败**返回非 0；仍失败的（上次就红）不算回归，已修复的单列出来。内嵌数据便于手算，不依赖任何工具。
2. **生产版**（`production/`）：真实 `go test -json` + `go-junit-report v2.1.0` 产出 JUnit XML，门禁 `cmd/gate` 对比基线快照、检查缺陷库里标 `Fixed` 的缺陷是否有回归用例守住。跑通四类结果、report-only 可退、缺陷闭环独立的阻断、以及基线缺失的 exit 2。

## 跑法

前置：Go 1.24+（`go-junit-report` 需 `go install github.com/jstemmer/go-junit-report/v2@v2.1.0`）。

### 原理版（不需要 Docker）

```bash
cd tools/examples/53.10-regression/principle
go run .
# 新增失败 [TestCart] / 仍失败 [TestPay] / 已修复 [TestCoupon]
# 门禁阻断：exit 1
```

### 生产版（远程 Ubuntu 24.04.1 / Docker 均可）

```bash
cd tools/examples/53.10-regression/production
sh run_all.sh
# 主路径 rc=1；report-only rc=0；缺陷未守住 rc=1；补齐后 rc=0；基线缺失 rc=2
```

`run_all.sh` 用 `REGRESS_FAIL` 环境变量注入「哪些用例本次失败」，让同一份代码可复跑出不同快照。真实项目里失败来自代码本身，不需要这个开关。

## 真实输出索引（raw/）

| 文件 | 内容 |
|---|---|
| `principle.txt` | 原理版本机 / 远程原生 / 本地 Docker 三端输出，逐字一致 |
| `remote-native.txt` | 远程 Ubuntu 24.04.1 / Go 1.24.5 原生：生产版九段完整回显，退出码 1/0/1/0/1/2 |
| `local-docker.txt` | 本地 Docker 29.9.2 / `golang:1.24.5-alpine`：同一脚本全部路径，退出码逐字一致 |
| `remote-docker-note.txt` | 远程 Docker 因宿主负载（load 21）编译停滞的如实记录与处理 |

## 版本与环境

- 远程服务器：Ubuntu 24.04.1，内核 6.8.0-48-generic，Go 1.24.5 linux/amd64，Docker 29.10.2。
- 本地 Docker：29.9.2，`golang:1.24.5-alpine`（linux/arm64）。
- 依赖钉死：`go-junit-report v2.1.0`（`go install ...@v2.1.0`）；项目本身 `go.mod` 用 Go 1.24，无第三方依赖。
- 验证只创建远程 `/root/luban5310-20261216/` 与容器 `luban5310-docker`（已删除），未删除远程既有容器、镜像、目录或数据。

## 浮动说明

- `go test` 的 `time=` 属性每次不同，正文只引用退出码、用例名与统计数，这些可复现。
- 「哪些用例失败」由 `REGRESS_FAIL` 决定，是注入值不是随机值；换一组注入会得到不同快照，正文已写明输入。
