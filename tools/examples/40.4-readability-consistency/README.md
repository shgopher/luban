# 40.4 代码可读性与一致性：可运行代码

对应节：[40.4 代码可读性与一致性](../../v2/L3-质量属性/40-可维护性/40.4-代码可读性与一致性.md)。

两层演示：原理版用 Go 标准库自己写一个扫描器，把行数、参数、圈复杂度、嵌套、命名一致性数出来；生产版用钉死版本的 `golangci-lint` 把同样的阈值锁进 CI，给出真实回显与失败路径。

## 跑法

### 原理版（零依赖，标准库）

```bash
cd principle
GO111MODULE=off go run main.go
```

输出见 `raw/principle.txt`。核心逻辑在 `main.go` 的 `complexity()`（遍历 AST 数判定点）与 `maxDepth()`（递归算最大嵌套层数）。样本故意埋了四种不一致：同一概念三种命名、5 个参数、5 层嵌套、一个多余的两行函数。

### 生产版（golangci-lint v2.4.0）

本机环境是 golangci-lint v1.52.2（内嵌 go1.20），读不了 Go 1.25 的模块（真实报 `panic: unsupported version: 4`，见 `raw/lint-local-v1-panic.txt`）。用镜像站前缀拉取官方 v2.4.0 镜像来跑：

```bash
docker pull docker.m.daocloud.io/golangci/golangci-lint:v2.4.0

# 复现告警：production/bad/ 是嵌套 5 层的坏样本
docker run --rm -v "$PWD/production/bad":/work -w /work \
  docker.m.daocloud.io/golangci/golangci-lint:v2.4.0 \
  golangci-lint run ./...

# 通过态：production/good/ 拆掉嵌套、补卫语句、命名统一、注释齐全
docker run --rm -v "$PWD/production/good":/work -w /work \
  docker.m.daocloud.io/golangci/golangci-lint:v2.4.0 \
  golangci-lint run ./...
```

两个子目录各自带 `go.mod` 与 `.golangci.yml`（v2 格式），都能直接跑。`bad/` 的回显见 `raw/lint-focus.txt`（4 issues），`good/` 见 `raw/lint-fixed.txt`（`0 issues.`）。

## 真实输出

| 文件 | 内容 |
|---|---|
| `raw/principle.txt` | 原理版扫描器的完整输出：22 行函数被判“参数多/嵌套深”，命名一致性 33/100 |
| `raw/lint-focus.txt` | v2.4.0 + 六检查器：4 issues（gocognit 1 + nestif 1 + revive 2），退出码 1 |
| `raw/lint-focus-four.txt` | 只开四度量检查器（去掉 dupl / revive）：2 issues，退出码 1 |
| `raw/lint-fixed.txt` | 拆掉嵌套、补卫语句后：`0 issues.` |
| `raw/lint-v1config-on-v2.txt` | v1 格式配置在 v2.4.0 下被拒：`unsupported version of the configuration: ""`，退出码 3 |
| `raw/lint-fail-missing-config.txt` | `-c nope.yml`：`can't read viper config ... no such file or directory`，退出码 3 |
| `raw/lint-local-v1-panic.txt` | 本机 v1.52.2 扫 Go 1.25 模块：`panic: unsupported version: 4`，退出码 2 |

## 会漂的数

- 原理版的“平均长度 4.7 字符 / 中位数 5 字符”取决于样本里的标识符，样本不变则稳定。
- `golangci-lint` 的 issue 数取决于检查器版本与配置；钉在 v2.4.0 与给出的配置可复现上表数字。
- 镜像站前缀 `docker.m.daocloud.io/library/` 只影响拉取速度，容器内是官方镜像；网络环境不同可换成可达的镜像站。

## 边界

- 原理版是教学实现：词表硬编码、只扫单文件，不处理跨包与复杂 AST 节点；生产要用成熟工具。
- 配置里的阈值是起点不是标准答案；字段含义与默认值以所用版本官方文档为准。
- 本次未访问远程服务器，未删除任何容器、镜像或文件。
