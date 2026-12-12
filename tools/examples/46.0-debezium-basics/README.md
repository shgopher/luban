# 46.0 CDC 上手（Debezium）示例包

对应正文：[46.0 CDC 上手：Debezium 的 connector、快照与位点](../../../v2/L4-组件与技术/46-数据架构/46.0-CDC上手-Debezium.md)

两层演示，分开跑，互不依赖：

| 目录/文件 | 层 | 依赖 | 跑法 |
|---|---|---|---|
| `principle/` | 原理版：轮询丢中间态 / 日志留变更 / 快照位点对齐 | 只要 Go | `cd principle && go run .` |
| 根目录 `run.sh` | 生产版：MySQL 8.0.46 + Kafka 3.7.0 + Debezium 2.7.3 装起连验退 | Docker + Compose | `bash run.sh 2>&1 | tee raw.txt` |
| `mysql84-incompat.txt` | 版本坑：MySQL 8.4.6 + Debezium 2.7.3 的真实报错 | 复现需 mysql:8.4.6 | 见文件头注释 |

## 版本（钉死）

- `mysql:8.0.46`：**不能用 8.4**，Debezium 2.7.3 取快照起点时执行 `SHOW MASTER STATUS`，8.4 已删除该语句（见 `mysql84-incompat.txt`）。
- `apache/kafka:3.7.0`：单节点 KRaft，不需要 ZooKeeper。
- `debezium/connect:2.7.3.Final`：里面已带 `io.debezium.connector.mysql.MySqlConnector`。

## 端口

| 用途 | 宿主机 | 容器内 |
|---|---|---|
| MySQL | 13346 | 3306 |
| Kafka（宿主机排查用） | 19094 | 9092 / 19094 |
| Connect REST | 18084 | 8083 |

## 生产版跑法

```bash
bash run.sh 2>&1 | tee raw.txt
```

脚本一次做完十段：S0 环境 → S1 镜像 → S2 起栈 → S3 建表建账号 → S4 快照 → S5 增量 → S6 位点 → S7 密码错 → S8 schema 信封 → S9 offsets 不可改 → S10 退。全程约 6–8 分钟（1 核 1.9 GB 机器，Connect 插件扫描本身就要十几秒）。

只跑其中一段不方便——脚本按顺序写，S5 依赖 S4 注册的连接器。要保留现场排查，注释掉最后的 `docker compose down -v` 即可。

## 原理版跑法

```bash
cd principle
go run .
```

输出见 `../principle-raw.txt`，与正文「原理版」一节逐行对应。

## 文件清单

| 文件 | 说明 |
|---|---|
| `docker-compose.yml` | 三个服务；MySQL 的 binlog 参数、Kafka 的 KRaft 与双监听、Connect 的三个内部 topic 与堆上限都在这里 |
| `connector-orders.json` | 注册用的 connector 配置（含 connector 级关 schema 信封的两行） |
| `run.sh` | 生产版十段流程，输出即 `raw.txt` |
| `raw.txt` | 一次完整运行的真实回显（未编辑） |
| `mysql84-incompat.txt` | MySQL 8.4 与 Debezium 2.7.3 的不兼容现场 |
| `principle/main.go`、`go.mod` | 原理版 Go 程序 |
| `principle-raw.txt` | 原理版真实输出 |

## 实测环境

Ubuntu 24.04.1 LTS / x86_64 / 1 核 1.9 GB 内存 / Docker 29.10.2 / Docker Compose v5.8.1 / Go 1.27.1。

内存压得很紧：Kafka 堆 512 MB、Connect 堆 384 MB、MySQL buffer pool 16 MB；在 1.9 GB 机器上三个一起跑会用到 swap，能跑但启动慢。

## 会漂的数

- `SHOW MASTER STATUS` 的 `File`/`Position`、`Executed_Gtid_Set` 每次重建卷都不同（正文里的 1854 / `:1-12` 是其中一次）。
- `connect_offsets` 里的 `pos` / `gtids` 跟着写入增长（正文引用的 2951 / `:1-15` 是其中一次）。
- 快照事件的 `source.pos` 等于注册前那个 Position，所以它也每次不同。
- `mysql84-incompat.txt` 里的 binlog 文件位置同样只是一次运行的值。

判据不看这些具体数字，看关系：快照三条的 `pos` 相同且等于注册前的 Position；停掉期间 topic 条数不变、resume 后正好多出停写的那两条。
