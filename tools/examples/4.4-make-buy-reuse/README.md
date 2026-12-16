# 4.4 Make / Buy / Reuse 决策：示例区

对应节：[4.4 Make / Buy / Reuse 决策](../../../v2/需求/4-技术决策与ROI/4.4-Make-Buy-Reuse决策.md)。

三份程序，共享同一组参数（单位万元；单价均为示例，换成自己的账单/合同再决策）：

- `main.go`：正文原理版 + 完整算例。三年 TCO、回本点、两张敏感性网格、月度成本结构。`go run main.go`。
- `principle/main.go`：20 行原理版，只算「累计成本 + 回本点」两个动作，输出与完整算例前三行一致。`go run principle/main.go`。
- `prod/`：生产版。成本项放 `params.csv`、初始/退出成本放 `init.csv`，改报价只改 CSV。`cd prod && go run . .`；换一组参数用 `go run . <目录>`。

## 跑法

前置：Go 1.24+（本地实测 1.27.1，远程 1.24.5），或 Docker + alpine:3.20。

```bash
go run main.go                      # 完整算例
go run principle/main.go            # 原理版
cd prod && go run . .               # 生产版：读当前目录 CSV
cd prod && go run . sales8          # 换成销售口头 8% 涨幅的参数目录 → 决策翻转
```

容器跑（远程 Ubuntu 24.04 / Docker 29.10.2 与本地 Docker Desktop 29.9.2 同法）：

```bash
CGO_ENABLED=0 go build -o tco44 main.go
docker run --rm -v "$PWD:/w" -w /w alpine:3.20 ./tco44
```

## 真实输出（原始回显在 raw/）

完整算例 `main.go` 输出 sha1 `0af01b7a54aa18846a8952b2397c9d1adafea208`（不含文件头的程序输出），
四个环境逐字一致：本机 go1.27.1/darwin、远程 go1.24.5/linux 原生、远程 alpine:3.20 容器、本地 alpine:3.20 容器。
原始回显：`raw/local-go1.27.1.txt`、`raw/remote-native-go1.24.5.txt`、`raw/remote-docker-alpine.txt`、`raw/local-docker-alpine.txt`。

关键数（正文引用）：

| 项 | 值 |
|---|---|
| 三年总成本（不含退出） | 自建 1750.4、买 1965.0、复用 590.8 万 |
| 含退出成本 | 自建 1750.4、买 2065.0、复用 630.8 万 |
| 回本点（自建 vs 买） | 第 26 个月（2.2 年），3 年末自建省 214.6 万；含买退出成本差距 314.6 万 |
| 复用相对买 | 3 年省 1374.3 万 |
| 敏感性 | 回本点随订阅涨幅×用量增长在 20–32 月之间变化，最差格「不回本」 |
| 成本结构（首年） | 自建人力 75.9%、买订阅 81.9%、复用人力 55.1% + 平台分摊 23.0% |

## 决策翻转（改 CSV、不改代码）

生产版 `prod/` 里三套参数目录：

- `.`：合同写明的订阅年涨 38%（=涨价 15%×用量 20%）→ 第 26 月回本，自建省 214.6 万。
- `sales8/`：销售口头承诺 8% 涨幅、用量 0 增长 → 买三年 1566.4 万，**36 月内不回本**。同一套自建参数，只改 `params.csv` 一个数字，结论翻转。

原始回显：`raw/remote-docker-failure-flip.txt`。

## 失败路径（真实回显，见 raw/remote-docker-failure-flip.txt）

| 输入 | 结果 | 退出码 |
|---|---|---|
| `grow=abc`（订阅涨幅填成非数字） | `参数错误 订阅费（首年 32 万/月） grow："abc" 不是数字` | 2 |
| 自建只有初始成本、没有成本项 | `方案 "self" 只有初始成本、没有成本项——漏项` | 2 |

两条都在远程 alpine 容器里真跑过，程序主动报错而不是算出一个看似合理的错数。

## 浮动说明

- `math.Pow(1+grow, m/12)` 的浮点累加在不同 Go 版本/架构上末位可能有 0.1 万级差异；输出用 `%.1f` 保留一位，四个环境逐字一致。
- 所有收入/单价都是示例口径，不是任何真实公司账单；真实决策请替换 `params.csv` 与 `init.csv` 后重跑。

## 验证环境

- 本机：go1.27.1 darwin/arm64；Docker Desktop 29.9.2 + alpine:3.20（digest sha256:d9e853e87e55…）。
- 远程：Ubuntu 24.04.1 / go1.24.5 linux/amd64 / Docker 29.10.2 + alpine:3.20（同 digest）。
- 优先级：按用户要求先远程原生与远程 Docker 验证，再补本地 Docker；口令未使用未落盘（公钥 BatchMode），只建 `/root/luban44-20261216/` 自建目录与 --rm 容器，未删远程任何既有内容。
