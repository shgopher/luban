# 70.1 内容生产与审核 示例区

对应书稿：[70.1 内容生产与审核](../../../v2/L4-组件与技术/70-内容与社交/70.1-内容生产与审核.md)

本目录给 70.1 的三层演示：**原理版**（条件更新 + 去重 + 验签，40 余行 Go 标准库）、**压测对照**（800 条内容 / 5000 次回调的 A/B，远程 Linux 复跑）、**生产版**（MySQL 8 + Redis 8.10.2 + Go 1.27.1 服务 + mock 机审 HTTP + Kafka 3.7.0 重投证据）。

## 目录

```
70.1-review/
├── go.mod                      # 根模块（principle、sim 无第三方依赖）
├── principle/main.go           # 原理版：一条内容走完重复 / 伪造 / 迟到回调
├── sim/main.go                 # 压测对照：正确版 vs 无条件 UPDATE（last-write-wins）
├── mysql_concurrency.sh        # 20 并发 MySQL 条件更新 / 无条件更新 / 唯一键去重
├── redis_checks.sh             # Redis SET NX PX 去重 + INCR/EXPIRE 限流
├── prod/                       # 生产版（独立 Go 模块，go-sql-driver/mysql v1.9.3）
│   ├── schema.sql              # content_state / content_outbox / audit_callback_dedup
│   ├── main.go                 # /content、/callback、/content/{id}、/admin/switch + mockaudit
│   ├── cmd/sign/main.go        # 生成回调 HMAC 签名（给 verify.sh 造重复/伪造/迟到回调）
│   ├── verify.sh               # 生产版 9 组验收：正常 + 4 条失败路径 + 开关回退
│   └── run-local.sh            # 一条命令在本地 Docker 跑完整生产版并自动清理
├── kafka/verify.sh             # Kafka 3.7.0 同 key 重复投递，消费端读到两条
└── raw/                        # 原始输出（生成时间 2026-12-18）
    ├── 01-principle-remote.txt       # 远程 Ubuntu + golang:1.27.1-bookworm
    ├── 02-sim-remote.txt             # 远程 Ubuntu + golang:1.27.1-bookworm（Linux amd64）
    ├── 03-mysql-concurrency-local.txt# 本地 Docker mysql:8.4.3（远程磁盘满，回退本地）
    ├── 04-redis-checks-remote.txt    # 远程 Ubuntu + redis:8.10.2
    ├── 05-prod-local.txt             # 本地 Docker：MySQL 8.4.3 + Redis 8.10.2 + Go 1.27.1
    └── 06-kafka-local.txt            # 本地 Docker：apache/kafka:3.7.0
```

## 怎么跑

### 1. 原理版（远程 Docker 或本地 Docker）

```bash
# 在 golang:1.27.1-bookworm 容器里，工作目录挂成本目录
gofmt -l principle sim && go vet ./... && go run ./principle
```

`raw/01-principle-remote.txt` 是远程 Ubuntu（x86_64，Docker 29.10.2，1 核 2 GB）输出，关键结果：

```
m1   machine_pass         -> published/public（affected rows=1）
m1   machine_pass         -> 重复回调，跳过
f1   human_pass           -> 验签失败，丢弃
r1   post_review_reject   -> rejected/private（affected rows=1）
m2   machine_pass         -> 当前 rejected 不允许，affected rows=0，丢弃
最终状态: rejected private
状态轨迹: machine_reviewing/private -> published/public -> rejected/private
```

### 2. 压测对照（远程 Docker）

```bash
go run ./sim
```

`raw/02-sim-remote.txt`：`go1.27.1 linux/amd64`，800 条内容、5000 次回调。正确版违规驳回后上线 0、正常内容被错误下线 0、终态不一致 0；无条件 UPDATE 对照分别是 200 / 600 / 400。耗时、P50/P99 每次会漂（远程单核为 135 ms / P50 1.593µs / P99 9.608µs），**计数结果稳定**。

### 3. MySQL 20 并发（本地 Docker mysql:8.4.3）

```bash
docker run -d --rm --name luban701-mysql -e MYSQL_ALLOW_EMPTY_PASSWORD=yes mysql:8.4.3
MYSQL_CMD="docker exec -i luban701-mysql mysql --protocol=tcp -h127.0.0.1 -uroot" \
  OUT_DIR=/tmp/luban701-mysqlconc bash mysql_concurrency.sh
```

`raw/03-mysql-concurrency-local.txt`：条件更新 affected rows 之和 = 1（`version=1`）；无条件 UPDATE = 20（`version=20`）；唯一键插入 = 1 行。脚本默认连 `127.0.0.1:13390`，可用 `MYSQL_CMD` 覆盖。**远程 Ubuntu 执行该步时磁盘被并行任务占满（df 100%），MySQL 容器初始化失败，故回退本地 Docker；版本从 mysql:8 的 8.4.13 换成 8.4.3，结论一致。**

### 4. Redis 去重与限流（远程 Docker redis:8.10.2）

```bash
docker run -d --rm --name luban701-redis redis:8.10.2
REDIS_CMD="docker exec -i luban701-redis redis-cli" bash redis_checks.sh
```

`raw/04-redis-checks-remote.txt`：第一次 `SET NX` 返回 `OK`，第二次空（没抢到），`EXISTS=1`；`INCR` 依次 1、2，`EXPIRE 60` 后 `TTL=59` 秒。

### 5. 生产版全链路（本地 Docker，一条命令自动清理）

```bash
bash prod/run-local.sh
```

需要本机已有镜像 `mysql:8.4.3`、`redis:8.10.2`、`golang:1.27.1-bookworm`。脚本起三容器（同一 Docker 网络 `luban701-net`）→ 灌 `schema.sql` → 构建并启动 `mockaudit`（:9091）与 API（:8080）→ 跑 `prod/verify.sh` → 删除容器、网络与 `bin/`。`raw/05-prod-local.txt` 覆盖：

1. 正常发布：`POST /content` 同事务写 `content_state` + `content_outbox`，机审 pass 回调 `applied`，终态 `published/public v2`；
2. 重复回调：Redis 层挡一次（`redis_duplicate`），删掉 Redis 键后再投由 MySQL 主键挡（`mysql_duplicate`）；
3. 伪造签名（`bad_signature`）与时间戳越界（`stale_timestamp`），状态不变；
4. 乱序：复审驳回先到 → `rejected/private v3`，另一路旧 `machine_pass` 迟到 → `stale, affected=0`，终态不回滚；
5. 机审 500 / 超时 → 保守转 `human_reviewing/private`，人审 `human_pass` → `published/public v3`；私密态出流校验：public `visible=false`、author `visible=true`；
6. 回退开关：`/admin/switch?mode=safe` 后 pass 也转人审、切回 `normal` 恢复自动发布；
7. Redis 暂停时回退 MySQL 唯一键：照常 `applied`，重投 `mysql_duplicate`；恢复后 `PONG`；
8. 非法开关参数返回 400；9. 汇总 `content_state rows=6`、`audit_callback_dedup rows=9`、`outbox pending=0 sent=6`。

### 6. Kafka 重复投递（本地 Docker apache/kafka:3.7.0）

```bash
bash kafka/verify.sh
```

`raw/06-kafka-local.txt`：同 key `1` 生产两条相同回调，单分区消费端读到两条 —— 证明 Kafka 是「至少一次」，业务必须靠 MySQL 唯一键 + 条件更新兜底。脚本跑完自动删容器。**远程服务器无 Kafka 镜像且磁盘仅剩几百 MB，故该步只在本地 Docker 执行。**

## 浮动说明

- 每次运行的 `audit_id`（`m-<content_id>-<纳秒>`）不同，`raw/05-prod-local.txt` 里的 ID 与时间戳每次复跑都会变，但状态、version、去重计数一致。
- 压测的耗时、吞吐、P50/P99 随机器核数变化；计数不变。
- `prod/go.sum` 由 `go mod tidy` 生成（`go-sql-driver/mysql v1.9.3`、`filippo.io/edwards25519 v1.1.0`）。
