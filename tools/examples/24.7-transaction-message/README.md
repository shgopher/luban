# 24.7 事务消息：可运行示例

对应正文：[24.7 事务消息：半消息 / 回查](../../../../v2/L1-分布式原理/24-分布式事务/24.7-事务消息.md)。

两层演示 + 真实回显，没有伪代码：

- `principle/`：不依赖任何外部组件，`go run .` 就跑完四种结局（正常提交、确认丢失回查转正、回滚丢弃、UNKNOWN 超限丢弃）。用 `map` 代替本地事务表、用切片代替 Broker，只为把状态迁移看清楚。
- `production/`：真 RocketMQ 5.3.0（NameServer + Broker）+ 真 MySQL 8.0.46，`rocketmq-client-go/v2 v2.1.1` + `go-sql-driver/mysql v1.8.1`，回查读真库；四条路径各有真实回显，`-dry-run` 是可退开关。
- `verify.go`：消费端从真实 topic 拉全部消息，证明「只有转正的消息对消费者可见」。
- `conf/broker.conf`：Broker 配置全文，回查间隔缩到 3s、超时 6s 便于现场观察（生产默认是 60s / 6s）。
- `raw/`：本机与远程原始回显，文件名即环境；正文输出从这里摘录。

## 跑法

### 原理版（不需要 Docker / MQ / MySQL）

```bash
cd principle && go run .
# 远程 Linux：
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/luban247-principle .
scp /tmp/luban247-principle root@<host>:/tmp/ && /tmp/luban247-principle
```

`raw/local-principle.txt` 与 `raw/remote-principle.txt` 逐字一致。

### 生产版（本机 Docker，独立网络，不碰已有容器）

```bash
# 1. 一次性起环境（独立 network + 端口；不删除任何已有容器）
docker network create luban247-net
docker run -d --name luban247-namesrv --network luban247-net -p 19876:9876 \
  -e "JAVA_OPT_EXT=-Xms256m -Xmx256m -Xmn128m" \
  docker.m.daocloud.io/apache/rocketmq:5.3.0 sh mqnamesrv
docker run -d --name luban247-broker --network luban247-net \
  -p 10911:10911 -p 10909:10909 -p 10912:10912 \
  -v "$PWD/production/conf/broker.conf:/home/rocketmq/conf/broker.conf:ro" \
  -e "JAVA_OPT_EXT=-Xms512m -Xmx512m -Xmn256m" \
  docker.m.daocloud.io/apache/rocketmq:5.3.0 sh mqbroker -c /home/rocketmq/conf/broker.conf

# 2. MySQL：复用已有容器，只建自己的库（不删不改别的库）
docker exec <your-mysql> mysql -uroot -p<pw> -e "CREATE DATABASE IF NOT EXISTS lab247 DEFAULT CHARACTER SET utf8mb4;"

# 3. 四条路径（每次一个新 orderID，不覆盖旧数据）
cd production && go build -o /tmp/luban247-prod .
/tmp/luban247-prod -scenario commit       # 正常两段提交
/tmp/luban247-prod -scenario rollback      # 本地回滚 → 丢弃
/tmp/luban247-prod -scenario lost-ack      # 回 UNKNOWN → 等回查 ~6s → 转正
/tmp/luban247-prod -scenario unknown       # 15 次回查全 UNKNOWN → 丢弃

# 4. 可退：只打印、不连任何组件、不写行
/tmp/luban247-prod -dry-run -scenario commit

# 5. 失败路径
/tmp/luban247-prod -dsn 'root:x@tcp(127.0.0.1:1)/lab247'   # MySQL 拒连 → 退出码 2
/tmp/luban247-prod -ns 127.0.0.1:1                          # MQ 拒连 → 退出码 5

# 6. 消费端验证「只有转正的消息可见」
go run -tags verify verify.go
```

程序只 `CREATE TABLE IF NOT EXISTS` / `INSERT ... ON DUPLICATE KEY UPDATE` / `SELECT` 自己建的 `tx_log247` 表；不 DROP、不 DELETE、不 TRUNCATE 任何表。生产脚本不删容器、不删镜像、不删远程对象。

## 真实回显

原理版（本机 M1 / Go 1.27.1 与远程 Linux 6.8 / Go 1.24.5 逐字一致）：

```
场景1 正常两段提交
  ① 半消息 m1 落盘，消费者不可见
  ② 收到 COMMIT → m1 转正，消费者可见

场景2 确认丢了，靠回查转正
  ① 半消息 m2 落盘，消费者不可见
  ↻ 第1次回查 m2：本地已提交 → 转正，消费者可见

场景3 本地回滚，回查丢弃
  ① 半消息 m3 落盘，消费者不可见
  ↻ 第1次回查 m3：本地已回滚 → 丢弃

场景4 始终 UNKNOWN，回查超限
  ① 半消息 m4 落盘，消费者不可见
  ↻ 第1次回查 m4：仍 UNKNOWN → 等下一轮
  ↻ 第2次回查 m4：仍 UNKNOWN → 等下一轮
  ↻ 第3次回查 m4：仍 UNKNOWN，超上限 → 丢弃 + 告警
```

生产版关键读数（详见 `raw/local-prod-*.txt`）：

| 场景 | 本地事务表 | 回查次数 | 消费者可见？ |
|---|---|---|---|
| commit | COMMITTED | 0（自己回 COMMIT） | 是 |
| rollback | ROLLED_BACK | 0（自己回 ROLLBACK） | 否 |
| lost-ack | COMMITTED | 1 | 是（回查转正） |
| unknown | 无结论 | 15（触顶） | 否（丢弃） |

消费端验证（`raw/local-prod-visible.txt`）：消费组 `G247_Verifier` 从真实 topic 只读到 **2 条**——`order-247-commit-*` 与 `order-247-lost-ack-*`；回滚与 UNKNOWN 超限的两条不在其中。这正是「半消息对消费者不可见，只有转正的消息才进真实 topic」的直接证据。

## 浮动说明

- 回查间隔由 `broker.conf` 的 `transactionCheckInterval=3000`（3 秒）与 `transactionTimeOut=6000`（6 秒）决定；生产默认分别是 60000 与 6000，本示例为现场观察而缩短。
- `orderID` 带毫秒时间戳，每次运行不同；正文只引用可读的 `order-247-<场景>` 前缀。
- RocketMQ Go 客户端在 `ROLLBACK` / `UNKNOWN` 时打印 `executeLocalTransaction but state unexpected`，这是 v2.1.1 的日志文案（它把非 COMMIT 状态统称 unexpected），**不表示本地事务失败**；Broker 收到的状态由回查结果决定，以消费端可见性为准。
