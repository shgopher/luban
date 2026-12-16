# 4.1 技术投入的收益模型：可复跑证据

对应正文：[4.1 技术投入的收益模型](../../../v2/需求/4-技术决策与ROI/4.1-技术投入的收益模型.md)。

本目录只放能在真实机器上跑出来的东西；正文里出现的每个数字都能在这里找到回显。

## 1. 原理版：四笔账（Go，纯标准库）

输入全部写死，输出与机器无关，三端逐字一致（14 行输出 sha1 `29ac9dea…`）：

| 环境 | raw 文件 |
|---|---|
| 本机 go1.27.1 darwin/arm64 | `raw/local-go1.27.txt` |
| 远程 Ubuntu 24.04.1 / go1.24.5 原生 | `raw/remote-go1.24-native.txt` |
| 远程 Docker 29.10.2 / `golang:1.24-alpine`（go1.24.13）跑静态二进制 | `raw/remote-docker-go1.24.txt` |

复跑：

```bash
cd principle
go run main.go                       # 本机
# 远程：CGO_ENABLED=0 go build -o roi main.go
#       docker run --rm -v $PWD:/w -w /w golang:1.24-alpine ./roi
```

四笔账输出：增收 +270.00 万（悲观 138.24 万）、折现三年合计 2.487、避险三场景 EL 60/100/100 万、提效 106.25 人日 / 21.25 万。

## 2. 生产版：远程 Docker 里的 ROI 评估工具

验证优先级：先远程 Ubuntu 24.04.1，优先远程 Docker（`golang:1.24-alpine`），未退本地。工具读 CSV 基线，按 A/B/C/D 证据分级折扣算年收益与三年现值，输出 GO / NO-GO。

环境钉死：远程 Ubuntu 24.04.1、内核 6.8.0-48-generic、Docker 29.10.2、`golang:1.24-alpine`（go1.24.13）。

```bash
cd /root/luban41-20261216
CGO_ENABLED=0 go build -o roi_tool roi_tool.go
# [1] 正常：四项目，D 级「架构更优雅」被判 NO-GO
docker run --rm -v $PWD:/w -w /w golang:1.24-alpine ./roi_tool baseline.csv
# [2] 失败路径一：未知等级 Z
docker run --rm -v $PWD:/w -w /w golang:1.24-alpine ./roi_tool baseline-bad.csv   # exit=1
# [3] 失败路径二：文件不存在
docker run --rm -v $PWD:/w -w /w golang:1.24-alpine ./roi_tool nope.csv           # exit=1
```

真实回显：`raw/prod-docker.txt`。输入：`production/baseline.csv`、`production/baseline-bad.csv`。

- 正常：payment-success A 级 270 万 ×1.0 → 三年现值 671.45 万 GO；ci-speed B 级 ×0.7、search-revamp C 级 ×0.5；D 级「架构更优雅」标 999 万也判 NO-GO；GO 项现值合计 1194.64 万。
- 失败一：`unknown grade "Z" for mystery (want A/B/C/D)`，exit=1。
- 失败二：`open csv: open nope.csv: no such file or directory`，exit=1。

## 3. 会漂的数字 / 口径提醒

- 折现系数精确值是 0.909090…/0.826446…/0.751315…，三年合计精确 2.486852（程序打 2.487，正文按两位写 2.486/约 2.5 倍）。程序输出是精确计算，不写死表里的四舍五入值。
- 避险净收益有两套口径：稳态净（EL − 年运维）与首年净（EL − 投入 − 年运维）。原稿混用，正文按「首年 / 稳态」两列拆开。
- 提效 106.25 人日是 11.33h × 0.3 × 250 ÷ 8 的结果；原稿写 106 人日、21 万是取整，程序给精确值。
- 客单价、订单量、折现率、折算率都是写死的算例输入，不是任何公司的真实数据；换数要重算。

## 4. 远程清理口径

只在远程创建 `/root/luban41-20261216/`，跑完删除本次自建的 6 个文件（roi / roi_tool / main.go / roi_tool.go / baseline.csv / baseline-bad.csv），目录留空；没有删除任何远程既有容器、镜像、目录或数据。口令未使用、未落盘（公钥 BatchMode）。
