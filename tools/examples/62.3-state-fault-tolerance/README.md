# 62.3-state-fault-tolerance：状态管理与容错的可跑环境

[62.3 状态管理与容错](../../../v2/L4-组件与技术/62-实时计算与流处理/62.3-状态管理与容错.md) 的两层演示。

## 环境（2026-12-17 远程实测，跑完已清理）

- 服务器：Ubuntu 24.04.1 LTS，x86_64，1 核 / 1.9G 内存 + 4G swap，高负载共享机
- Docker 29.10.2
- 基础镜像 `flink:1.20.6-scala_2.12-java11`（Flink 1.20.6 / OpenJDK 11）
- 派生镜像 `flink-state:1.20.6`：基础镜像 + `openjdk-11-jdk-headless`（要 `javac` 编作业）+ `/ckp` 属主给 flink
- 集群形态：standalone session 集群，1 JobManager（704m 进程内存，REST 绑 `127.0.0.1:18081`）+ 1 TaskManager（1024m，1 slot，托管内存比例 0.2，RocksDB 拿到 120795957 字节共享 cache）
- checkpoint / savepoint 落在命名卷 `luban623-ckp` 的 `/ckp` 下，两个容器共享
- 原理版：Go 1.27.1（标准库，零依赖），在 `golang:1.27.1-bookworm` 容器里 `--network none` 跑
- 作业代码：`demo.CounterJob`，文件源（Operator State 记 offset）→ `keyBy` → `ValueState` 计数（RocksDB 增量 checkpoint）→ `print`

## 为什么作业用 Java 而不是 Go

Flink **没有 Go API**，官方接口只有 Java/Scala、Python（PyFlink）、SQL 四套。按全书「Go 优先、宿主语言例外」的约定，生产版用 Flink 的主语言 Java；原理版用 Go 把 barrier 对齐/非对齐的骨架手写一遍，不依赖 Flink、不联网也能跑。

## 目录

| 文件 | 是什么 |
|---|---|
| `run.sh` | 把下面所有命令按顺序收拢成一条脚本（装 → 起 → 原理版 → 生产版 → 回滚 → 两条失败路径） |
| `teardown.sh` | 退场：删 `luban623-*` 容器、网络、卷、派生镜像，确认残留为空 |
| `Dockerfile` | 派生镜像：补 JDK，并把 `/ckp` 属主给 flink |
| `app/CounterJob.java` | 生产版作业：`FileLineSource`（`CheckpointedFunction` + `ListState<Long>` 记 offset）→ `Counter`（`KeyedProcessFunction` + `ValueState<Long>` 计数、每 2 秒打 `STATE` 心跳）→ `print`；`--version v2` 故意给输出 +1000，用来演示回滚 |
| `principle/main.go` + `go.mod` | 原理版：模拟两条输入通道，对齐 / 非对齐 / 无 checkpoint 三种情况的快照与恢复 |
| `data/events.txt` | 600 行输入（A / B 交替），生产版每行延迟 500ms |
| `principle-raw.txt` | 原理版真实输出 |
| `prod-excerpt.txt` | 生产版关键回显摘录（JM / TM 日志、savepoint、回滚、失败路径） |
| `fail-readonly.txt` | 失败路径：checkpoint 目录只读时 `flink run` 的完整报错（remote 原样拉回） |
| `fail-unshared.txt` | 失败路径：checkpoint 目录不共享时 JM 的恢复报错摘录（remote `docker logs` 拉回） |

## 原理版怎么跑

```bash
cd principle
go build -o demo . && ./demo
```

不需要容器、不需要网络、不需要 Java。真实输出见 `principle-raw.txt`：对齐快照 `A=5 B=3 offset=(4,4)`，恢复重放 8 条；非对齐快照 `A=3 B=1 + 在途 4 条`，恢复先补算 4 条再重放 8 条；两条路最终都回到 `A=8 B=8`。

## 生产版怎么跑

```bash
./run.sh          # 装 + 起 + 编译 + 提交 + 故障恢复 + 回滚 + 两条失败路径
./teardown.sh     # 退（删容器、网络、卷、派生镜像；保留基础镜像）
```

前置：Docker 可用，`127.0.0.1:18081` 空闲，可用内存 ≥ 1.5G。脚本只操作 `luban623-*` 的容器 / 网络 / 卷和 `flink-state:1.20.6`，不碰 62.0 的 `flink-*` 资源。

关键步骤（与正文命令一致，逐条实测）：

```bash
# 1. 造派生镜像
docker pull flink:1.20.6-scala_2.12-java11
docker build -t flink-state:1.20.6 .

# 2. 网络 + 共享卷 + JM + TM
docker network create luban623-net
docker volume create luban623-ckp
docker run -d --name luban623-jm --network luban623-net -p 127.0.0.1:18081:8081 \
  -v "$PWD:/work" -v luban623-ckp:/ckp \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: luban623-jm
jobmanager.memory.process.size: 704m
parallelism.default: 1
state.checkpoints.dir: file:///ckp/checkpoints
state.savepoints.dir: file:///ckp/savepoints" \
  flink-state:1.20.6 jobmanager

docker run -d --name luban623-tm --network luban623-net \
  -v "$PWD:/work" -v luban623-ckp:/ckp \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: luban623-jm
taskmanager.memory.process.size: 1024m
taskmanager.numberOfTaskSlots: 1
taskmanager.memory.managed.fraction: 0.2" \
  flink-state:1.20.6 taskmanager

# 3. 编译作业
docker exec luban623-jm bash -c \
  'cd /work/app && rm -rf classes && mkdir -p classes && javac -cp "/opt/flink/lib/*" -d classes CounterJob.java && jar cf counter.jar -C classes .'

# 4. 提交 v1
docker exec luban623-jm flink run -d -c demo.CounterJob /work/app/counter.jar \
  --input /work/data/events.txt --interval 5000 --timeout 60000 \
  --ckp file:///ckp/checkpoints --version v1

# 5. 杀 TM 看恢复
docker kill luban623-tm && docker start luban623-tm

# 6. savepoint → v2（故意写错）→ 从同一 savepoint 回滚 v1
docker exec luban623-jm flink savepoint <job-id> file:///ckp/savepoints/v1
docker exec luban623-jm flink cancel <job-id>
docker exec luban623-jm flink run -d -s file:///ckp/savepoints/v1/<savepoint-id> \
  -c demo.CounterJob /work/app/counter.jar --input /work/data/events.txt \
  --interval 5000 --timeout 60000 --ckp file:///ckp/checkpoints --version v2
# 看 v2 输出后 cancel，再用同一个 savepoint 起 --version v1

# 7. 失败路径一：只读目录
docker exec luban623-tm mkdir -p /ckp/readonly && docker exec luban623-tm chmod 555 /ckp/readonly
docker exec luban623-jm flink run -d -c demo.CounterJob /work/app/counter.jar \
  --input /work/data/events.txt --interval 5000 --timeout 15000 \
  --ckp file:///ckp/readonly/ckp --version v1

# 8. 失败路径二：checkpoint 目录不共享（各写本地 /tmp）
#    提交 --ckp file:///tmp/ckp 的作业，等 checkpoint 完成后起第二个 TM，再杀第一个 TM
```

## 这次实测的真实数字（会随运行漂）

- 作业 JobID `17b1674dc503f69f0c9bde098cd00b1c`；checkpoint 1 用时 39407ms、体积 26112 B，checkpoint 14 用时 2471ms、体积 36322 B
- 杀 TM 前：`SOURCE snapshot offset=177`，`OUT> COUNT A=90` / `COUNT B=89`；JM 恢复日志 `Restoring job ... from Checkpoint 14 ... located at file:/ckp/checkpoints/17b1674dc503f69f0c9bde098cd00b1c/chk-14`
- TM 重新注册后：`SOURCE restored offset=177`，RocksDB `last checkpoint id 14`，输出从 `STATE A=89 / STATE B=88` 接上
- savepoint：`Savepoint completed. Path: file:/ckp/savepoints/v1/savepoint-17b167-e00ac590ed22`，恢复时 `SOURCE restored offset=302`
- v2：`OUT> STATE A=1151`、`COUNT A=1152`（151 + 1000）；v1 回滚：`OUT> STATE A=151`、`COUNT A=152`
- 失败路径一：`flink run` 退出码 1，`Caused by: java.io.IOException: Failed to create directory for shared state: file:/ckp/readonly/ckp/<jobid>/shared`
- 失败路径二：恢复 `Checkpoint 22` 时 `Caused by: java.io.FileNotFoundException: /tmp/ckp/<jobid>/shared/<uuid> (No such file or directory)`，作业 FAILED

JobID、checkpoint 编号、offset、savepoint 名、字节数每次都变，正文引用的是上面这一次；判据是「从最近 checkpoint 接上、不从 0 重来」。

## 笔记（踩过的，别再踩）

1. **官方镜像只有 JRE**：没有 `javac`，作业要先在派生镜像里装 `openjdk-11-jdk-headless` 才能编。
2. **入口脚本降权**：服务进程跑在 uid 9999（flink），命名卷挂上来是 root 所有 → `Failed to create directory for shared state`。派生镜像里 `mkdir /ckp && chown flink:flink /ckp` 解决。
3. **checkpoint 目录必须共享**：各写本地 `/tmp` 时，单机看着一切正常、checkpoint 也能完成，换一台 TM 恢复时才报 `FileNotFoundException`。
4. **checkpoint 目录不能只读**：`chmod 555` 后作业在建 checkpoint storage 时就初始化失败，`flink run` 直接退出码 1。
5. **启动阶段会有 `Not all required tasks are currently running`**：任务还没 RUNNING 时触发 checkpoint 会失败，这是启动噪声，等任务跑起来后 `completed` 才会开始增长。
6. **没有 TM 时恢复会一直重试**：杀 TM 后 JM 报 `NoResourceAvailableException` 并按重启策略重试，直到新 TM 注册；这段时间也算在 RTO 里。
7. **默认只留 1 份 checkpoint**：`state.checkpoints.num-retained` 默认 1，旧的成功后立刻删，目录里只剩最新 `chk-N`。
8. **`state.savepoints.dir` 已废弃**：Flink 1.20 提示 `Config uses deprecated configuration key 'state.savepoints.dir' instead of proper key 'execution.checkpointing.savepoint-dir'`，新配置用 `execution.checkpointing.savepoint-dir`。
9. **这台机器慢**：1 核 1.9G，新起的 TaskManager 注册要 40–70 秒；这期间作业若达到最大重启次数会直接 FAILED，复跑脚本要等 `/taskmanagers` 出现再杀旧 TM。