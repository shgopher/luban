# 25.5-snapshot：分布式快照（marker / barrier）

[25.5-分布式快照](../../../v2/L1-分布式原理/25-并发、冲突与幂等/25.5-分布式快照.md) 的配套代码与真实回显。

## 1. 原理版（另一组更小的数据：总额 135）

```bash
cd tools/examples/25.5-snapshot
go run minimal/main.go
```

输出见 `minimal/raw.txt`：

```text
P1 消费：d1=10，本地状态=10
P1 消费：d2=20，本地状态=30
P1 收到 marker：本地状态=30，此后到达记通道状态
P1 记通道状态：d3=5
核对：P0=100 + P1=30 + 通道=5 = 135
```

## 2. 三进程仿真（正文的 150 元账本）

```bash
cd tools/examples/25.5-snapshot
go run .
```

输出见 `raw.txt`：运行 A 一致（150），运行 B 非 FIFO 丢 d3（145）。环境见 `env.txt`。

## 3. 生产版（Flink 1.20.0）

远程 Linux 6.8.0-48-generic / Docker 29.10.2 上执行：

```bash
docker pull flink:1.20.0
docker network create luban255-net
docker run -d --name luban255-jm3 --network luban255-net --network-alias jobmanager \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: jobmanager
rest.address: jobmanager
rest.bind-address: 0.0.0.0" flink:1.20.0 jobmanager
docker run -d --name luban255-tm3 --network luban255-net \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: jobmanager
rest.address: jobmanager
rest.bind-address: 0.0.0.0" flink:1.20.0 taskmanager
```

把正文里的 SQL 保存为 `checkpoint.sql`，再提交：

```bash
docker run -d --name luban255-sql2 --network luban255-net flink:1.20.0 sleep infinity
docker cp checkpoint.sql luban255-sql2:/tmp/checkpoint.sql
docker exec luban255-sql2 /opt/flink/bin/sql-client.sh embedded -f /tmp/checkpoint.sql
```

提交回显、REST 作业状态、checkpoint 计数与失败日志见 `flink/raw.txt`。

## 浮动说明

- Go 两组输出是确定性的，不随机器浮动；远程 Docker/Flink 作业 ID、时间线和 REST 计数会随运行变化。
- `execution.checkpointing.storage=filesystem` 的修法未验证：提交后远程服务器失联，缺可继续访问的集群读取新计数。
- 远程容器、镜像、文件均未按清理流程删除；本次只创建和读取。
