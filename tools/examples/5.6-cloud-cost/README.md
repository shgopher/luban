# 5.6 云成本结构 · 示例区

- 对应节：[5.6 云成本结构](../../../../v2/L0-运行时底座/5-云计算基础/5.6-云成本结构.md)
- 说明：`bill.csv` / `volume.csv` 是**示例账本**，按云厂商账单导出（CUR）的字段形态构造，用于演示拆账方法，不是任何真实厂商或客户的账单。所有金额单位 USD。

## 文件

- `main.go` —— 原理版：Go 标准库把一张账单按四类维度拆开，算总账单、单位成本、影子成本、关掉闲置后的效果。
- `bill.csv` —— 15 行示例账单（service / category / resource_tag / usage_qty / unit / amount_usd / period）。
- `volume.csv` —— 两个月的订单数（业务量分母）。
- `queries.sql` —— 生产版 DuckDB 查询：四维度拆账、总账单 vs 单位成本、按标签归因、影子成本明细与占比。
- `fail.sql` —— 三条失败路径：没打标签的钱归因时消失、只看总账单误判、列名写错触发 Binder Error。
- `raw/` —— 真实回显（见下）。

## 跑法

原理版（无需外部依赖）：

```bash
cd tools/examples/5.6-cloud-cost
go run main.go
```

生产版（需 DuckDB CLI，钉死版本 v1.1.3，commit 19864453f7）：

```bash
cd tools/examples/5.6-cloud-cost
duckdb < queries.sql
duckdb < fail.sql          # 失败路径，最后一条是真报错
```

远程复现（Ubuntu 24.04.1）：

```bash
# 下载钉死版本 CLI
curl --noproxy '*' -sSL -o duckdb.zip \
  https://github.com/duckdb/duckdb/releases/download/v1.1.3/duckdb_cli-linux-amd64.zip
unzip -o duckdb.zip && chmod +x duckdb
./duckdb --version   # v1.1.3 19864453f7

# 原理版三端：本机 go run / 远程 go run / 远程静态二进制进 alpine:3.20 容器
CGO_ENABLED=0 go build -o costbin main.go
docker run --rm -v "$PWD/costbin:/costbin:ro" alpine:3.20 /costbin
```

## 真实输出（摘要）

原理版（本机 Go 1.27.1 / 远程 Go 1.24.5 原生 / 远程 alpine:3.20 容器，三端逐字一致，sha1 `9c19d2581a4ea619fb2af16a8f806e398bbfde18`）：

```
== 四类维度（12月, 美元）==
  compute     259.20
  network     233.28
  storage     121.00
  requests     39.60

11月总账单 263.90 / 100万单 -> 单位成本 263.9000 美元/百万单
12月总账单 653.08 / 110万单 -> 单位成本 593.7091 美元/百万单
账单增长 147.5%, 单量增长 10.0%, 单位成本增长 125.0%
影子成本(UNTAGGED) 91.28 美元, 占12月账单 14.0%
关掉闲置后 12月账单 561.80 -> 单位成本 510.7273 美元/百万单
```

生产版 DuckDB v1.1.3（远程 Ubuntu 24.04.1）四维度拆账与单位成本：

```
category  nov_usd  dec_usd  two_month_usd
--------  -------  -------  -------------
compute   86.4     259.2    345.6
network   85.5     233.28   318.78
storage   56.0     121.0    177.0
requests  36.0     39.6     75.6

period   bill_usd  orders   usd_per_1m_orders
-------  --------  -------  -----------------
2026-11  263.9     1000000  263.9
2026-12  653.08    1100000  593.7091
```

三条失败路径（`fail.sql` 真实回显）：

```
-- A: 按标签归因时，UNTAGGED 的钱凭空消失
attributed_usd = 561.8 ; total_minus_attributed = 91.28

-- B: 只看总账单 -> 账单涨 147.5% 像是失控；对上单量只涨 10.0%
-- C: 列名写错
Binder Error: Referenced column "amount" not found in FROM clause!
```

## 浮动说明与验证边界

- 金额与订单数是**构造的示例**，不是真实账单；方法可复现，数字只用于演示「账单涨 147.5% 而单量涨 10% → 单位成本涨 125%」这一类判断。
- `duckdb` 与 `go run` 在这个数据集上是确定性输出，三端（本机 Go、远程 Go、远程 Docker）逐字一致；唯一噪声是 DuckDB CLI 启动时写到 stderr 的 `<jemalloc>: Out-of-range conf value: narenas:0` 警告，不影响查询结果。
- 真实云厂商账单导出（CUR）、标签体系、折扣报价**未验证**：缺云账号与厂商报价权限，正文对此明确标注，不编造折扣数字。
- 远程验证只建 `/root/luban56-20261216/` 自建目录与临时容器（`--rm`），未删除远程任何既有内容；口令未使用、未落盘（密钥 BatchMode 登录）。
