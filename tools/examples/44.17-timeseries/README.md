# 44.17 时序数据库：可复跑示例

对应正文：[44.17 时序数据库：Gorilla 压缩、时间分区、TTL](../../../v2/L4-组件与技术/44-数据库/44.17-时序数据库.md)。

## 环境

- 远程 Ubuntu 24.04.1，Docker 29.10.2，Go 1.24.5；ClickHouse 镜像钉死 `clickhouse/clickhouse-server:24.8.14.39`。
- 复用实验容器 `luban444-ch`，只新建 `luban4417` 库与表；按用户约定**没有删除远程任何容器 / 镜像 / 文件 / 数据**。
- 时间以 UTC 计：数据锚点 2026-12-10 00:00:00 到 2026-12-12 17:59:45，15 秒粒度，2 指标 × 2 区域 = 63360 行。

## 原理版（本机可跑）

```bash
cd principle && go run main.go
```

`main.go` 把时间戳 DoD 和浮点 XOR 真正打包成比特流，逐点打印位数；输出见 `raw/principle-output.txt`。

## 生产版（远程 Linux）

```bash
cd production
bash run.sh       # 建表、生成并插入 63360 行、降采样、区间查询、四条失败路径、可退
bash verify2.sh   # 复位 TTL 与 codec 后重测（并行会话曾改掉表设置）
bash verify3.sh   # 按小时分区的整块 TTL 丢弃 + 同数据量的公平 codec 对照
```

`setup` 的前置是已有一个 24.8.14.39 容器；若从零开始，按正文「装 → 起 → 连」命令启动同名容器即可，三个脚本都只往自己的库写。

## 原始回显索引

| 文件 | 内容 |
|---|---|
| `raw/principle-output.txt` | 三点手算：时间戳 82 bit、值 78 bit；1000 点真实比特流 |
| `raw/01-env.txt`、`raw/02-tables.txt` | 版本与三张表的真实 DDL |
| `raw/03-insert.txt` | 63360 行、6.0 MB JSON、两表与降采样表的行数 |
| `raw/04-parts-before.txt` | 按天分区：23040 / 23040 / 17280 行 |
| `raw/05-codec-bytes.txt` | 中间测量（行数因 TTL 不等），说明见文件首行；公平版见 12 |
| `raw/06-rollup.txt` | 15840 行分钟聚合；与原始表同分钟 avg/max/count 对拍一致 |
| `raw/07-ttl-after.txt` | 2 天 TTL 合并后：12-10 分区仍有 5176 行（块里混着未过期点） |
| `raw/08-pruning.txt` | EXPLAIN 显示按天查询只读 1/3 分区；query_log 读到 17280 行 / SelectedParts=1 |
| `raw/09-failures.txt` | ORDER BY 缺失 `Code: 42`、TTL 表达式 `Code: 450`、Gorilla 用于 String `Code: 36`、坏时间戳 `Code: 41` |
| `raw/10-rollback.txt` | TTL 改 30 天、值列 codec 改回 LZ4 的真实回显 |
| `raw/11-partition-drop.txt` | 按小时分区：合并前 6 块 3840 行 → 合并后 0 块 0 行，整块丢弃实证 |
| `raw/12-codec-fair.txt` | 同 63360 行：Gorilla+DoubleDelta 618683 B vs 默认 LZ4 643263 B，只省 24580 B（3.8%） |

## 浮动说明

- TTL 用的是「现在 − 2 天」的相对时间，重跑时过期边界会变；正文只引用本次实测的分区行数，换日期重跑数字必然不同。
- 按天分区那次没有整块丢弃，是因为每天的块里还有未过期点；`ttl_only_drop_parts=1` 只丢「整块都过期」的块，按小时分区才复现整块丢弃。
- 压缩字节数与合并状态有关，脚本都跑了 `OPTIMIZE ... FINAL`；未合并时读数会偏大。
- `query_log` 里全表 `count()` 被 ClickHouse 优化成读元数据（read_rows=1），不能拿来和范围查询的 17280 行比加速比。
