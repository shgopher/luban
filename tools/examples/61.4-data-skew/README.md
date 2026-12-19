# 61.4-data-skew：数据倾斜与调优的可跑示例

对应节：[61.4 数据倾斜与调优](../../../v2/L4-组件与技术/61-大数据处理/61.4-数据倾斜与调优.md)。

两层演示：

- **原理版** `principle/main.go`：纯 Go、零依赖，20 万条 Zipf 数据、10 个分区，手算未加盐 / 加盐 10 / 加盐 100 的倾斜比，并验证「加盐 + 二次合并」结果逐 key 一致。
- **生产版** `app/skew_demo.py`：真实 Spark 3.5.10（`apache/spark:3.5.10-python3`），同一批 20 万条输入，跑 groupByKey 基线、reduceByKey map 端预聚合、加盐两阶段、null 倾斜、广播小表 join 与两条失败路径，并输出各 task 的分区行数 max/avg。

## 环境（2026-12-18 实测）

- 生产版：本机 Docker `linux/aarch64`，镜像 `apache/spark:3.5.10-python3`（经 `docker.m.daocloud.io` 镜像站拉取，digest `sha256:d79ec39f0552167c9f706ba372458a41b608ffe2f7227dd9e692f653361b377a`，与 Docker Hub 一致）；镜像内 Spark 3.5.10 / Java 11.0.33 / Python 3.10.12；单容器 `local[1]`，driver 512m，容器内存上限 1800m。
- 原理版：macOS 本机 Go 1.27.1；另在本地 Docker `golang:1.27.1-bookworm`（linux/arm64）复跑，输出逐字一致（见 `logs/principle-linux.txt`）。
- 远程验证说明：远程 Ubuntu 服务器（1 核 1.9G，Docker 29.10.2）已拉好同一镜像并尝试运行，但当时宿主机 load average 约 30（并发容器占满 1 核），Spark 作业超过 420 秒仍未跑完，按「远程不可行再回退本地 Docker」在本地 Docker 完成。远程临时目录与探针容器已清理。

## 目录

| 文件 | 是什么 |
|---|---|
| `principle/main.go` | 原理版：Go 手写 Zipf 采样、哈希分区、加盐与二次合并校验 |
| `principle-raw.txt` | 原理版真实输出（macOS Go 1.27.1） |
| `app/skew_demo.py` | 生产版：PySpark 3.5.10，七个场景 + 失败路径 + `--mode baseline` 回退 |
| `raw.txt` | 生产版完整场景的真实输出（从 `logs/local-full.log` 摘录，未改数字） |
| `raw-baseline.txt` | 生产版回退模式（不加盐）的真实输出 |
| `logs/` | 原始日志（`local-full.log`、`local-baseline.log`、`principle-linux.txt`） |
| `run.sh` | 一键跑生产版完整场景 + 回退模式 |
| `teardown.sh` | 兜底清理同名容器（容器本身用 `--rm`） |

## 原理版怎么跑

```bash
cd principle && go run main.go
```

纯标准库，不需要 Spark / Docker / 网络。输出（`principle-raw.txt`）：

```text
参数：records=200000 keys=3000 alpha=1.3 partitions=10 seed=42
分布：最高频 key=k0000 出现 55141 次，占全量 27.6%

方案            最大分区    平均   倾斜比(max/avg)
未加盐               62863    20000     3.14x
加盐 10             25356    20000     1.27x
加盐 100            21430    20000     1.07x

加盐 10 后做二次合并：与原结果逐 key 一致=true（2842 个 key，合计 200000 条）
```

## 生产版怎么跑

```bash
./run.sh
```

如果 Docker Hub 拉不动，先拉镜像站同名镜像并指定 `IMG`：

```bash
IMG=docker.m.daocloud.io/apache/spark:3.5.10-python3 ./run.sh
```

前置：Docker 可用，容器可用内存 ≥ 1.8G，单次完整运行约 2–3 分钟。脚本只创建 `--rm` 临时容器 `luban614-prod` / `luban614-baseline`，不删除任何既有容器或镜像。

真实回显关键数字（`raw.txt` / `raw-baseline.txt`）：

- **两层同一批输入**：Spark 输入校验 `records=200000 distinct_keys=2842 top_key=k0000 top_count=55141 (27.6%)`，与 Go 原理版完全一致。
- **基线 groupByKey**：10 个分区行数最大 66,318、平均 20,000、倾斜比 **3.32×**（Go 原理版用 FNV-1a 分区为 62,863 / **3.14×**，哈希函数不同，量级一致）。
- **reduceByKey map 端预聚合**：shuffle 写出的 key 数从 200,000 条降到 **2,842** 条；分组后每分区 key 条数 max 316 / avg 284 = **1.11×**。
- **加盐 10 + 二次合并**：第一阶段分区行数 max 26,042 / avg 20,000 = **1.30×**（Go 为 **1.27×**）；二次合并后 `两阶段结果与直接聚合逐 key 一致=True（direct=2842 keys, merged=2842 keys, top_count=55141）`。
- **失败路径 1（漏二次合并）**：`k0000` 变成 10 行 `k0000#0..9`（5416..5590，求和 55141），第一阶段总 key 数 13,417 ≠ 2,842。
- **失败路径 2（去重场景加盐）**：原始去重数 2,842，加盐后 13,417，结果错。
- **null 倾斜**：40,000 条 null 全进一个分区（max 40000 / avg 4000 = **10.00×**）；加 100 个随机后缀后 max 5600 / avg 4000 = **1.40×**。
- **join 倾斜**：SortMergeJoin 分区行数 max 63,662 / avg 15,988 = **3.98×**；BroadcastHashJoin 计划命中 `BroadcastHashJoin`，4 个分区 max 40,252 / avg 39,971 = **1.01×**，两种 join 行数同为 159,885。
- **可退回退**：`--mode baseline` 不加盐 reduceByKey 输出 `distinct_keys=2842 total=200000 top_key=k0000 count=55141`，答案与加盐两阶段一致，可随时切回。

浮动说明：所有数字由 `RECORDS=200000`、`KEY_COUNT=3000`、`ALPHA=1.3`、`SEED=42`、`SALT_SEED=20261218` 与 `PARTITIONS=10` 决定；改任意参数数字都会漂。原理版与生产版的数据生成器逐位一致，但分区哈希不同（原理版用 FNV-1a，PySpark `groupByKey` 用内置 `portable_hash`，Spark SQL join 用 Murmur3），所以两层最大分区数略有差异，倾斜比同量级。`raw.txt` 里的 `各分区` 是本次运行的分区号顺序，换 Spark 版本或改哈希种子会变。