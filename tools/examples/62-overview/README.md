# 62-overview：实时计算与流处理 · 七笔账

对应节：[第 62 章 实时计算与流处理 · 概论](../../../v2/L4-组件与技术/62-实时计算与流处理/0-概论.md)。

这个小程序只用 Go 标准库，把 62.0–62.6 每一节最该记住的一组数用固定输入重算一遍。它不启动 Flink、Kafka、ClickHouse，也不替代各节自己的原理版与生产版；它只负责让「概论里的七组数字」在任何一台有 Go 的机器上都能一模一样地跑出来。

## 跑法

前置：Go 1.27.1（或可用的较新版本）。不读文件、不联网、不取系统时间、不用随机数，不需要任何环境变量之外的前置。

```bash
cd tools/examples/62-overview
gofmt -l .            # 无输出
GO111MODULE=off go vet main.go
GO111MODULE=off go run main.go
```

本次验证在远程 Ubuntu 服务器的 Docker 里完成（`--rm` 跑完即删、`--network none` 不联网），钉死镜像 `golang:1.27.1-bookworm`：

```bash
docker run --rm --network none -v "$PWD":/src -w /src \
  -e GO111MODULE=off golang:1.27.1-bookworm \
  sh -c 'gofmt -l .; go vet main.go && go run main.go'
```

远程环境：`Ubuntu 24.04.1 LTS`，内核 `Linux 6.8.0-48-generic x86_64`，`Docker version 29.10.2, build 57d3ebd`，容器内 `go version go1.27.1 linux/amd64`。原始回显见 [raw/remote-docker.txt](raw/remote-docker.txt)。

## 真实输出

```text
[1] Flink 上手：24 个词（hello/spark/flink/world 各 6）；快照 offset=5 hello=2 spark=1 flink=1 world=1；offset=10 hello=3 spark=3 flink=2 world=2；第 15 条崩溃 → 从 offset=10 恢复，重放 14 条，两轮共处理 29 次（多 5 次）
[2] 时间语义：10 条事件；按处理时间 2/2/2/2/2；事件时间+30s 3/1/1/1/1（7 条，丢 3 条）；+300s 5/2/1/1/1（10 条，丢 0 条）
[3] 窗口与水位线：12 条事件 / 10s 滚动窗；delay=0 → 2/4/2/2（丢 2 条）；delay=5 → 3/4/2/2（丢 1 条）；delay=20 → 4/4/2/2（丢 0 条）
[4] 状态与容错：两条通道各 8 条、barrier 在第 4 条后；对齐快照 A=5 B=3（缓冲 2 条），非对齐快照 A=3 B=1 + 在途 4 条；两条路都重放 8 条、最终 A=8 B=8
[5] Exactly-once：20 条 / 每 5 条一个 checkpoint；at-least-once 崩在 7 → 22（+2）；2PC 三种正确时机 → 20/20/20；commit 早于 checkpoint → 25（+5）
[6] 引擎选型：10 key / 1000 事件，K1=601（60.1%）；Flink P=2 负载 932/68，P=4 负载 798/134/34/34；Kafka P=2 负载 231/769；2→4 迁移 7/10 个 key
[7] 实时数仓：9 条事件 → 7 个窗口，gross=920 net=720；append-only 反例写入 8 行，gross=1120 net=920（多 200）
```

同一次验证里连跑两遍并 `diff -s`，两份输出完全一致；`gofmt -l .` 无输出、`go vet main.go` 退出码 0、`go run` 两次退出码均为 0。

## 七笔账的输入与口径

| 行 | 对应节 | 输入（写死在 `main.go`） | 算法要点 |
|---|---|---|---|
| `[1]` | 62.0 Flink 上手 | 24 个词（hello / spark / flink / world 各 6），每 5 条一次快照，崩在第 15 条 | `offset=10` 快照装回 3/3/2/2，重放 11..24 共 14 条，两轮 29 次，多 5 次 |
| `[2]` | 62.1 流处理模型与时间语义 | 10 条订单事件的事件时间与到达时间 | 处理时间按到达秒数分桶；事件时间按水位 `maxET - delay` 关桶，`delay=30/300` |
| `[3]` | 62.2 窗口与水位线 | 12 条事件 / 10s 滚动窗 | 到一条推一次水位、关窗，`delay=0/5/20`，流结束刷出剩余窗口 |
| `[4]` | 62.3 状态管理与容错 | 两条通道各 8 条事件，barrier 在第 4 条后 | 对齐存 A=5 B=3 并缓冲 2 条；非对齐存 A=3 B=1 + 4 条在途；都重放 8 条 |
| `[5]` | 62.4 Exactly-once 语义 | 20 条事件，每 5 条一个 checkpoint | 逐场景算最终可见条数：22/20/20/20/25 |
| `[6]` | 62.5 Flink 与 Kafka Streams | 10 个 key 共 1000 条事件，K1=601 | FNV-32a 哈希；Flink 走 key group（`maxParallelism=8`），Kafka 按分区取模，算 P=2/4 负载与迁移 key 数 |
| `[7]` | 62.6 实时数仓 | 9 条订单事件（重复投递、迟到退款） | 按订单号留最高版本去重，按「窗口 + 区域」主键 upsert；另留 append-only 列表对比 |

## 会浮动的数

这七行**不会浮动**：输入写死、无随机数、无时间依赖、无外部依赖，换机器、换 Go 小版本都应与上面逐字一致。会变的是各节真实组件里的基准（吞吐、恢复耗时、checkpoint 大小等），那些数字在 62.0–62.6 各自目录里按当时的容器和硬件实测，不在本程序的承诺范围内。

## 清理

远程验证用 `--rm` 启动容器，结束后又执行了 `docker rm -f` 与 `rm -rf /tmp/luban62-overview` 清理临时目录；`docker ps -a` 中已无 `luban62` 相关容器，宿主机上不留镜像层以外的临时数据。