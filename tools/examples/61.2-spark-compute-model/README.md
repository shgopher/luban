# 61.2 Spark 计算模型 · 示例区

对应节：[61.2 Spark 计算模型](../../../v2/L4-组件与技术/61-大数据处理/61.2-Spark计算模型.md)

这一目录有两条独立的演示线，数据不共享：

- **原理版**（`principle/main.go`）：33 行 Go，不依赖 Spark，只算窄依赖 / 宽依赖、stage 数和 shuffle 逻辑记录数。输入参数写死为 200000 条记录、2000 个 key、4 个分区。
- **生产版**（`app/*.py` + `run.sh`）：在 Ubuntu 24.04.1 + Docker 29.10.2 的 `apache/spark:3.5.10-python3` 镜像里起 standalone 集群（1 核 / 1968 MiB），用 PySpark 实跑 groupByKey、reduceByKey、cache、热点 key、join 策略与回滚，并从 Spark event log 读出真实字节数。

Spark 没有官方 Go API（官方只提供 Scala / Java / Python / R 接口），所以生产版用 PySpark，原理版仍用 Go。两层用的是同一组逻辑参数（20 万条、2000 个 key、4 个分区），但生产版数据是随机生成的 90 位十六进制载荷，两层数字只在「记录条数 / key 数 / 分区数」上对齐，字节数只能看生产版实测。

## 跑法

### 原理版

```bash
cd tools/examples/61.2-spark-compute-model/principle
go run main.go
```

真实输出（同时存于 `principle-raw.txt`）：

```text
数据：200000 条，2000 个 key，4 个分区（每分区 50000 条，每 key 每分区 25 条）
map/filter  : shuffle 记录       0，stage 1
groupByKey  : shuffle 记录  200000，stage 2
reduceByKey : shuffle 记录    8000，stage 2，缩小 25.0 倍
```

### 生产版

前置：Linux 机器，Docker 可用，端口 31377 / 31380 / 31381 空闲，可用内存 ≥ 1.5 GiB，本地有 Python 3（只用来生成数据与解析 event log）。

```bash
cd tools/examples/61.2-spark-compute-model
./run.sh          # 起集群、生成数据、跑两组作业、解析 event log
./teardown.sh     # 删掉 spark612-master / spark612-worker / spark612-net
```

`run.sh` 只操作 `spark612-*` 容器和 `spark612-net`，不会碰机器上别的容器。第一次运行会拉取 `apache/spark:3.5.10-python3` 镜像。

### 单独看某一步

```bash
# 只解析某个 event log
python3 scripts/event_jobs.py logs/app-20261217190234-0008

# 只重跑 join 策略（容器已在跑时）
docker exec spark612-master /opt/spark/bin/spark-submit \
  --master spark://spark612-master:31377 --deploy-mode client \
  --executor-memory 512m --driver-memory 512m --conf spark.executor.cores=1 \
  --conf spark.eventLog.enabled=true --conf spark.eventLog.dir=/tmp/spark-events \
  /work/app/join_only.py /work/data/records.txt /work/data/dim.txt
```

## 实测环境与版本

| 项 | 值 |
|---|---|
| 系统 | Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic |
| 机器 | 1 核，1968 MiB 内存 |
| Docker | 29.10.2, build 57d3ebd |
| 镜像 | `apache/spark:3.5.10-python3` |
| Spark | 3.5.10 |
| Scala | 2.12.18 |
| JDK | OpenJDK 11.0.33 |
| Python（容器内） | 3.10.12 |
| 提交参数 | `--executor-memory 512m --driver-memory 512m --conf spark.executor.cores=1` |

## 真实输出摘要

### 1. groupByKey vs reduceByKey（`logs/app-20261217190234-0008`）

数据 `data/records.txt`：200000 条，每行 100 字节（`key-0000` + 空格 + 90 位十六进制），总共 20,000,000 字节。

```text
JOB 0 desc=groupByKey stages=2
  STAGE 0 tasks=4 input=20335424B shuffleWrite=17551278B/144rec
  STAGE 1 shuffleRead=17551278B/144rec readBytesPerTask=[4554041, 4281757, 4485269, 4230211]
JOB 1 desc=reduceByKey stages=2
  STAGE 2 tasks=4 input=20335424B shuffleWrite=37723B/144rec
  STAGE 3 shuffleRead=37723B/144rec readBytesPerTask=[9704, 9272, 9616, 9131]
```

作业自身打印：

```text
JOB groupByKey elapsed_s=60.9 RESULT ('SUM', 18000000, 'KEYS', 2000)
JOB reduceByKey elapsed_s=11.9 RESULT ('SUM', 18000000, 'KEYS', 2000)
```

- 逻辑 KV 条数：groupByKey 200000 条，reduceByKey 4 个分区 × 2000 个 key = 8000 条，缩小 25.0 倍。
- 实测 shuffle 字节：17,551,278 B vs 37,723 B，约 465.3 倍。
- event log 里的 `144rec` 是底层写出的记录块数（两边一样），不能当成逻辑 KV 条数。

### 2. 缓存（同一次 event log）

```text
JOB 2 cache-off-1 STAGE 4 input=20335424B
JOB 3 cache-off-2 STAGE 5 input=20335424B
JOB 4 cache-on-1  STAGE 6 input=20335424B
JOB 5 cache-on-2  STAGE 7 input=759460B
```

- 不缓存：两次 `count()` 都把 20,335,424 B 的输入重新读了一遍。
- 缓存（`persist()` 默认 MEMORY_AND_DISK）：第一次读 20,335,424 B 后缓存下来，第二次只读 759,460 B（4 个缓存块，约 185.4 KiB/块），不再读原始文件。
- 日志有 `Added rdd_... in memory`，缓存块可回收，实测中第二次 action 直接命中缓存。

### 3. 热点 key 长尾（同一次 event log）

`data/skew.txt`：200000 条，90% 的 key 都是同一个 `hot`，其余 key 分散。

```text
JOB 6 desc=skew-groupByKey stages=2
  STAGE 8 shuffleWrite=17493301B/64rec
  STAGE 9 readBytesPerTask=[16186029, 344500, 494459, 468313]
```

4 个 reduce task 读到的字节：最大 16,186,029 B，最小 344,500 B，约 47 倍；最大的那个 task 占了总读入的 92.5%。

### 4. join 策略与回滚（`logs/app-20261217185429-0006`，`logs/join_only.log`）

`join_only.py` 里大表 200000 条（20,196,608 B），小表 `dim.txt` 2000 行（36,890 B）：

```text
JOB join-broadcast count=200000 elapsed_s=51.7 plan=['+- BroadcastHashJoin [key#2], [key#9], Inner, BuildRight, false']
JOB join-shuffle   count=200000 elapsed_s=13.0 plan=['+- SortMergeJoin [key#2], [key#9], Inner']
JOB join-rollback  count=200000 elapsed_s=7.6  plan=['+- BroadcastHashJoin [key#2], [key#9], Inner, BuildRight, false']
```

- 默认自动广播：小表被广播，大表 stage 1 的 shuffleWrite 只有 236 B / 4 rec（只搬 `count()` 的 4 个局部计数）；如果按 key 重分布，大表要搬 200000 条。
- 关掉自动广播（`spark.sql.autoBroadcastJoinThreshold=-1`）：退化成 SortMergeJoin，大表 shuffleWrite 496,006 B / 200000 rec，小表 10,821 B / 2000 rec，汇聚 stage shuffleRead 506,827 B / 202000 rec。
- 注意：`join_only.py` 只取 `count()`，payload 列被 Catalyst 裁剪，所以 shuffle 搬的是 key 列（约 496 KB），不是整行 20 MB；这仍然能看出「是否按 key 重分布 200000 条」的差别。
- 回滚：把阈值设回 `10485760`（10 MiB，Spark 默认值），执行计划恢复 `BroadcastHashJoin`，大表 shuffleWrite 回到 236 B / 4 rec。

### 5. 失败路径：executor 内存低于 Spark 下限（`logs/exec_mem_err.log`）

```bash
docker exec spark612-master /opt/spark/bin/spark-submit \
  --master spark://spark612-master:31377 --executor-memory 256m ... model_demo.py ...
```

```text
org.apache.spark.SparkIllegalArgumentException: [INVALID_EXECUTOR_MEMORY] Executor memory 268435456 must be at least 471859200. Please increase executor memory using the --executor-memory option or "spark.executor.memory" in Spark configuration.
```

## 目录说明

```text
principle/main.go        原理版 Go 代码（33 行）
principle-raw.txt        原理版真实输出
app/gen_data.py          生成 200000 条、2000 key、90 位十六进制载荷的数据
app/gen_skew.py          生成 90% 记录落在 hot key 的倾斜数据
app/model_demo.py        groupByKey / reduceByKey / cache off & on / 热点 key
app/join_only.py         join 广播 -> 关闭阈值 -> 回滚，三段对比
scripts/event_jobs.py    解析 Spark event log，按 job 汇总 stage 与 shuffle 指标
run.sh                   一键起集群、跑数据、跑作业、解析 event log
teardown.sh              删除本示例的容器与网络
logs/                    原始 event log 与作业日志（真实输出）
```

## 说明与坑

- **时间会漂**：`elapsed_s` 受机器负载影响，不同机器上会差很多；shuffle 字节、记录条数、stage 数、task 分布是可重复的结构性数字。
- **`Shuffle Records Written` 不是逻辑条数**：PySpark 会把一批 KV 打包成一条记录写出去，所以 event log 里两边都显示 144 条；逻辑条数用「20 万 vs 8000」的手算，或看 task 级记录数。
- **`collect()` 拉全量不一定马上 OOM**：我另用 1,000,000 行（约 99 MB）数据、driver 512m 试过 `collect()` 取全量行，作业能跑完（返回 1,000,000 行）；但数据再大、driver 内存再小就会失败，所以正文只把它写成有条件的风险，不当作已实测的必现故障。
- **event log 为什么有两份**：`app-20261217184636-0005` 是第一次跑（脚本里当时混了 join 段，job 描述被广播构建的内部 job 干扰）；之后把 join 拆到 `join_only.py`，`app-20261217190234-0008` 是干净的 model_demo 结果，正文引用的是 0008 和 join 的 0006。
- **原始输出**：`logs/model_demo.log`、`logs/join_only.log`、`logs/exec_mem_err.log` 都是实机原始日志；`.summary_app0005.txt` / `.summary_app0006.txt` / `.summary_app0008.txt` 是 `scripts/event_jobs.py` 的解析结果。