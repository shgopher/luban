# 4.2 成本-收益分析 · 示例区

对应正文：[4.2 成本-收益分析](../../../v2/需求/4-技术决策与ROI/4.2-成本-收益分析.md)。
本目录全部数字为**构造的示例数据**，用于演示判断过程，不是任何真实厂商报价或客户账单。资金单位统一为万元。

## 原理版 `principle/`

纯 Go 标准库，固定输入，把正文四笔账压成可 `go run` 的 40 行：

```bash
cd principle && go run main.go
```

四笔账：A/B 单位成本（0.0500 / 0.0800 元/千次）、三年 NPV（34.6056 万）与回收期（16.0 个月）、三档敏感性 NPV（悲观 −32.5394 / 中性 34.6056 / 乐观 101.7506 万）、自建/托管交叉点（46666.67 GB/月 = 45.57 TiB/月）。

三端逐字一致，sha1 `d3f79acd298ab01692ecc72a2bbb4330e29eb0c5`：

- 本机 Go 1.27.1 / darwin：`raw/principle-local-go1.27.txt`
- 远程 Ubuntu 24.04.1 原生 Go 1.24.5：`raw/principle-remote-go1.24.txt`
- 远程 Docker `alpine:3.20` 挂静态二进制：`raw/principle-remote-docker.txt`

## 生产版 `prod/`

Go CLI 读真实现金流 CSV，按可配置折现率算 NPV、累计与回本年份；只读输入、只写 stdout。

```bash
cd prod
CGO_ENABLED=0 go build -o cba .
./cba -csv cashflow.csv              # 正常：NPV=34.6056 万，payback_year=2
./cba -csv cashflow.csv -dry-run     # 可退：只校验，不计算
```

输入 `cashflow.csv` 两列 `year,amount`（万元）。回本年份 `payback_year` 是累计现金流转正的那一年：从 Y0 投入 40 万起算，第 16 个月（落在 Y2 内）累计由负转正，故输出 `2`。这也修正了旧稿「16 个月落在 Y1 内」的错误。

钉死版本：Go 1.24.5（远程原生）/ Go 1.27.1（本机），Docker `alpine:3.20`。远程验证目录 `/root/luban42-20261216/`，容器全部 `--rm`，未删远程既有内容。

### 六条路径的真实回显与退出码

| 路径 | 命令 | 退出码 | 证据 |
|---|---|---|---|
| 正常 | `./cba -csv cashflow.csv` | 0 | `raw/prod-local-go1.27.txt` |
| 可退 | `./cba -csv cashflow.csv -dry-run` | 0 | 同上 |
| 折现率非法 | `./cba -rate -1` | 2 | 同上 |
| 金额非数字 | `./cba -csv bad_amount.csv` | 7 | 同上 |
| 列数错 | `./cba -csv bad_cols.csv` | 6 | 同上 |
| 永不回本 | `./cba -csv never.csv` | 0（`payback_year=-1`） | 同上 |
| 文件不存在 | `./cba -csv missing.csv` | 3 | 同上 |

远程原生与远程 Docker 的正常路径回显分别在 `raw/prod-remote-go1.24.txt`、`raw/prod-remote-docker.txt`，与本机的 NPV、逐年折现值逐字一致。

### 折现率与三倍量的补充证据

- 折现率 5%：`NPV=41.6974`；15%：`NPV=28.4968`。同一份 `cashflow.csv`，`cumulative` 都是 50 万，NPV 差 13.2 万全由折现率造成。
- 开篇报价三份成本现金流（只填成本、比谁花得少）：托管当前量 `managed1x.csv` → `NPV=-54.7107`；托管三倍量 `managed3x.csv` → `NPV=-164.1322`；自建 `selfbuild.csv`（Y0 建设 6 万 + 每年 28 万）→ `NPV=-75.6319` 万。当前量托管便宜，三倍量自建便宜，交叉点在正文算出。
- 永不回本 `never.csv`：每年净 5 万，三年累计 −25 万，`payback_year=-1`，退出码 0——工具不报错，靠读结果判断。

三份新 CSV 已同步远程 `/root/luban42-20261216/prod/`，远程原生回显与本机逐字一致。

### 浮动说明

- 折现率改了，NPV 与回本年份都会变；正文固定 10%，因为三年系数和 2.486 便于手算对拍。
- 量级估算（1 人 40–60 万/年、等保三级 3–10 万/次、迁移占总投入 30–50%、退出占建设成本 20–50%）来自经验区间，不是本程序输出，也不当报价使用。
