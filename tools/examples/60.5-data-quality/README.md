# 60.5 数据质量 示例

对应正文：[60.5 数据质量](../../../v2/L4-组件与技术/60-数据平台与数仓/60.5-数据质量.md)

## 布局

```text
60.5-data-quality/
├── data/daily.csv                   # 30 天时间序列：行数 / 空值率 / 重复率 / 延迟 / GMV
├── principle/main.go                # 原理版：3σ vs 中位数 + MAD，多规则检测与门禁分级
├── production/
│   ├── quality_gate.py              # 生产版：Great Expectations 0.18.12 校验 + block/warn + 回滚
│   ├── gate.sh                      # 一条命令在 Docker 里跑 quality_gate.py
│   ├── rollback.sh                  # 把 published/prev.csv 恢复到 current.csv
│   └── data/orders_*.csv            # 1000 行正常数据、990 行 v2、四类坏数据与缺列数据
└── raw/                             # 远程 Ubuntu Docker 实跑原始回显
    ├── raw_principle.txt
    ├── raw_production.txt
    └── raw_mysql.txt
```

## 原理版（Go 1.27.1，标准库）

```bash
cd principle
GO111MODULE=off go run main.go ../data/daily.csv
```

- 本机（macOS，Go 1.27.1）与远程 Ubuntu 24.04.1 LTS 的 Docker 镜像 `golang:1.27.1-bookworm` 都跑过；`gofmt -l .` 无输出，`go vet` 无报错。
- 结果：注入异常 5 个，3σ 命中 0/5、误报 0；鲁棒检测命中 5/5、误报 0；D25/D26/D28 判 P0 阻断，D27/D29 判 P1 告警。
- D20 是合法大促尖峰，鲁棒检测会报，正文说明要把这类合法尖峰送白名单 + 人工确认。

## 生产版（Great Expectations 0.18.12，Docker）

前置：远程 Ubuntu 24.04.1 LTS、Docker 29.10.2、镜像 `python:3.11-slim`；GX 已按下面命令装进 `../pylibs`：

```bash
cd production
docker run --rm -v "$PWD/..":/work -w /work python:3.11-slim \
  pip install --target=/work/pylibs great_expectations==0.18.12
```

跑基线与坏数据：

```bash
DATA=data/orders_ok.csv MODE=block ./gate.sh
DATA=data/orders_dup.csv MODE=block ./gate.sh      # exit 1: unique(order_id) unexpected=6
DATA=data/orders_missing_col.csv MODE=block ./gate.sh   # exit 1: MetricResolutionError 缺 amount 列
DATA=data/orders_dup.csv MODE=warn ./gate.sh        # exit 0: DEGRADED，发布快照不变
./rollback.sh                                       # 恢复上一版并输出 ROLLBACK OK
```

真实回显见 `raw/raw_production.txt`：基线 PASS sha256 `a0c76a9e…`，v2 PASS sha256 `9b6d920e…` 且 prev 变为 `a0c76a9e…`；dup/bad_status/null/short 四条失败路径均 exit 1 且 current 保持 `9b6d920e…`；缺列走 `ERROR MetricResolutionError` 并阻断；warn 写 `DEGRADED`、exit 0；回滚后 current 回到 `a0c76a9e…`、`label=rollback`。

## MySQL 1093 与类型整改（Docker mysql:8.4.3）

已在远程 Ubuntu 的 Docker 镜像 `mysql:8.4.3` 实跑，原始回显在 `raw/raw_mysql.txt`：

- 同表自查询 `UPDATE` 报 `ERROR 1093 (HY000): You can't specify target table 'orders' for update in FROM clause`；
- 派生表绕法成功，`affected=3`；
- `information_schema.COLUMNS` 查出 `id int NOT NULL`、`shop_id int NULL`、`amount decimal(10,2) NULL`；
- 影子表 `orders_new` 回填 6 行后 `RENAME TABLE`，`id` 变为 `bigint`；
- 由元数据生成查空值语句，输出两条 `SELECT ... WHERE amount IS NULL`。

## 浮动说明

- `orders_ok.csv` 的 sha256 由文件内容决定，改动任何一个字节都会变化；新跑时以自己环境的输出为准。
- `quality_gate.py` 的 6 条规则阈值（行数 800–1200、amount 0–100000）绑定业务节奏，换数据集要重新设。
- 生产版与原理版使用不同数据（订单明细 vs 30 天时间序列），正文已明确标注，不要求输出数字相同。
- 远程验证完成后已清理 `/root/luban605-20261217` 与 `luban605-*` 容器、网络；共享镜像保留。