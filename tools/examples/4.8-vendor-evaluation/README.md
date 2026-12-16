# 4.8 外包与供应商评估 · 示例区

对应章节：[4.8 外包与供应商评估](../../v2/需求/4-技术决策与ROI/4.8-外包与供应商评估.md)。

一句话：同样的 4 家供应商、同一组分数，先看硬门槛淘汰，再加权打分，最后换权重做敏感性检验——冠军会不会换人，由数字说了算。

## 数据

`scorecard.csv`：4 家供应商 × 5 个维度（功能/稳定/安全合规/成本/服务，10 分制）+ 4 项门槛证据（cert 资质 / sla≥99.90 / exportable 数据可导出 / finance 财务）。A/B/C 过门槛，D 功能与成本最高但无资质（cert=no），用来演示「高分但不能过门槛，仍要淘汰」。

分数沿用原稿：默认权重下 A 7.55 / B 7.70 / C 6.85。

## 跑法

### 原理版（Go，纯标准库，不依赖任何组件）

```bash
cd principle && go run .
```

门槛淘汰用布尔证据、不进加权分；加权分 = Σ(维度×权重)；三套权重跑敏感性。数据写死在 `main.go`，便于手算对拍。

### 生产版（DuckDB 只读查询，对真实 CSV 跑 SQL）

```bash
# 在本目录（scorecard.csv 所在处）跑，duckdb 版本 v1.1.3 (19864453f7)
duckdb -c '.read production/eval.sql'     # 门槛 + 打分 + 敏感性
duckdb -c '.read production/fail.sql'     # 三条失败路径
```

DuckDB 会把 CSV 里的 `yes/no` 读成布尔真/假，所以门槛写成 `WHERE cert AND sla>=99.90 AND exportable AND finance`。全程只读查询，不建表落盘、不改 CSV；关掉终端即撤销。

远程获取 DuckDB（本机没有时）：

```bash
curl --noproxy '*' -sL -o duckdb.zip \
  https://github.com/duckdb/duckdb/releases/download/v1.1.3/duckdb_cli-linux-amd64.zip
unzip -o duckdb.zip && rm duckdb.zip
./duckdb --version   # v1.1.3 19864453f7
```

## 真实输出（raw/）

| 文件 | 环境 | 说明 |
|---|---|---|
| `raw/local-go1.27.txt` | 本机 Go 1.27.1 / darwin | 原理版基线 |
| `raw/remote-native-go1.24.txt` | 远程 Ubuntu 24.04.1 / Go 1.24.5 原生 | 原理版 |
| `raw/remote-docker-go1.24.txt` | 远程 Docker 29.10.2 / alpine:3.20 挂静态二进制 | 原理版 |
| `raw/remote-duckdb-eval.txt` | 远程原生 DuckDB v1.1.3 | 生产版门槛+打分+敏感性 |
| `raw/remote-duckdb-fail.txt` | 远程原生 DuckDB v1.1.3 | 三条失败路径 |
| `raw/remote-docker-duckdb-eval.txt` | 远程 Docker / debian:12-slim 挂 duckdb 二进制 | 生产版，与原生逐字一致 |
| `raw/remote-docker-duckdb-fail.txt` | 远程 Docker / debian:12-slim | 失败路径，除 jemalloc stderr 告警外逐字一致 |

三个 Go 输出 sha1 全部 `6b8527dfdcefddb6b4adb9fa19546df25157f0c0`，逐字一致。
DuckDB 生产版 eval 原生与容器输出逐字一致；fail 仅差首行 `<jemalloc>: Out-of-range conf value: narenas:0`（stderr 告警，不影响结果）。

## 关键数字（真实回显）

| 项 | 数值 |
|---|---|
| 默认权重冠军 | B 7.70（A 7.55 / C 6.85），领先 A 0.15 |
| 合规成本加重 | B 7.60（A 7.30 / C 7.25），领先扩大到 0.30 |
| 功能主导 | A 8.05 反超，冠军易主 |
| 门槛淘汰 | D 默认权重高达 8.80，但无资质，淘汰 |
| 失败路径一 | 不过门槛直接打分：D 8.80 排第一（错误结论） |
| 失败路径二 | 服务权重漏写为 0（和=0.90≠1）：B 6.90 / A 6.85，领先被压到 0.05 |
| 失败路径三 | 列名拼错 `stabilty`：`Binder Error: Referenced column "stabilty" not found` |

## 浮动说明

- 分数是构造的示例数据（沿用原稿 + 新增 D），不是任何真实供应商的真实评分；真实供应商的资质、SLA、报价与评分**未验证**（缺真实招标文件与合同），正文明确标注。
- Go 三个环境输出逐字一致；DuckDB 两个环境 eval 逐字一致。jemalloc 告警是该 DuckDB 构建向 stderr 打的，取 stdout 即可消除。
- 生产版远程工作目录 `/root/luban48-20261216/` 只写自建文件与 --rm 容器，未删远程任何既有内容。
