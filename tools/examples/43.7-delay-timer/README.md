# 43.7 延迟消息与定时消息：示例包

对应正文：[43.7 延迟消息与定时消息](../../../v2/L4-组件与技术/43-消息队列/43.7-延迟消息与定时消息.md)

这个包回答四个问题，每一个都有可复跑的实测输出：

1. 时间轮到底怎么转？误差为什么等于槽宽？（原理版，不需要任何外部组件）
2. RocketMQ 5.3.1 的延迟消息/定时消息，档位有多粗、任意时刻准不准、能定多久？
3. broker 重启，还没到期的定时消息还在不在？
4. 不用 MQ、自己落盘扫描，能不能做到“可取消 + 崩溃恢复 + 不重复”？

## 目录

| 路径 | 是什么 | 用什么跑 |
|---|---|---|
| `principle/` | 原理版：单层时间轮（3600 槽），虚拟时钟跑三种槽宽、真实时钟跑 20ms 槽、插入成本对比最小堆 | `go run ./principle`，不需要外部组件 |
| `rocketmq/` | 生产版一：RocketMQ 5.3.1 的 `DELAY` 档位、`TIMER_DELIVER_MS` 定时消息、3 天上限、同秒尖峰、broker 重启恢复 | `go run ./rocketmq -mode xxx`，需要 RocketMQ 5.3.1 |
| `delayedge/` | `DELAY` 属性的边界实测：写 0 立刻投递、写 19/25 发送成功但消息被吞（正文档位一节引用） | `go run ./delayedge`，需要 RocketMQ 5.3.1 |
| `mysqlscan/` | 生产版二：MySQL 落盘 + `FOR UPDATE SKIP LOCKED` 领取 + 租约 + 幂等键，含崩溃恢复与取消 | `go run ./mysqlscan -mode xxx`，需要 MySQL 8.0 |
| `conf/broker.conf` | broker 配置（`brokerIP1=127.0.0.1`、`timerWheelEnable=true`） | 挂进 broker 容器 |
| `run-rocketmq.sh` | 起 nameserver + broker、预建 topic、跑五个模式；`restart` 会自动重启 broker | `./run-rocketmq.sh all` |
| `run-mysql.sh` | 建表、灌 300 条任务、两次 worker（第一次在第 8 秒模拟 kill -9）、汇总 | `./run-mysql.sh` |
| `raw-*.txt` | 原始输出，正文里的数字全部来自这些文件 | — |

## 前置

```bash
# RocketMQ 5.3.1（单机 nameserver + broker；两个都跑在本机 loopback）
docker network create rmq437
docker run -d --name rmq437-ns --network rmq437 -p 9876:9876 apache/rocketmq:5.3.1 sh mqnamesrv

# 这台机器 Docker 只分到约 4G 内存，broker 默认 8G 堆会被 OOM 杀掉，必须限堆
docker run -d --name rmq437-broker --network rmq437 -p 10911:10911 -p 10909:10909 \
  -v "$PWD/conf:/home/rocketmq/conf-ext" \
  -e NAMESRV_ADDR=rmq437-ns:9876 \
  -e JAVA_OPT_EXT="-Xms512m -Xmx1024m -Xmn384m -XX:MaxDirectMemorySize=512m" \
  apache/rocketmq:5.3.1 sh mqbroker -c /home/rocketmq/conf-ext/broker.conf

# topic 必须预建：消费端先订阅、topic 不存在时会直接 panic（route info not found）
docker exec rmq437-broker sh -c 'cd /home/rocketmq/rocketmq-5.3.1/bin &&
  ./mqadmin updateTopic -n rmq437-ns:9876 -c DefaultCluster -t delay-437 -r 4 -w 4'

# MySQL 8.0（生产版二用，端口 13318）
docker run -d --name mysql437 -p 13318:3306 \
  -e MYSQL_ROOT_PASSWORD=demo -e MYSQL_DATABASE=demo -e TZ=Asia/Shanghai mysql:8.0
```

客户端：Go 1.27.1，`github.com/apache/rocketmq-client-go/v2 v2.1.2`（remoting 协议）、`github.com/go-sql-driver/mysql v1.9.3`。

## 跑法

```bash
go run ./principle                 # 原理版三段，约 5 秒
./run-rocketmq.sh all              # 档位 / 定时 / 上限 / 尖峰，约 3 分钟
./run-rocketmq.sh restart          # 定时消息 + 15 秒后重启 broker，约 1.5 分钟
go run ./delayedge                 # DELAY=0/19/25 边界实测，约 40 秒
./run-mysql.sh                     # 落盘扫描 + 崩溃恢复，约 1.5 分钟
```

## 会漂的数

- **到达时刻的误差**里有消费端拉取间隔（`waitAll` 200ms、push consumer 长轮询）和 broker 出轮节奏（`timerPrecisionMs=1000` 截到秒），换成别的机器会变。
- **插入成本 ns/op** 受机器、缓存、`b.N` 自调影响，看的是“随规模变化”的趋势，不是绝对值。
- **MySQL 那段的延迟中位数**取决于 `-interval`（默认 200ms）与 `-batch`（默认 50）。
- **崩溃后最长延迟**约等于租约长度（30 秒），这个数由配置决定，不是随机结果。

## 版本敏感

- RocketMQ 5.3.1 的 broker 只认 `TIMER_DELIVER_MS`；写成 5.0 文档里常见的 `__STARTDELIVERTIME` 会被当普通消息立刻投递（实测见正文）。
- `timerMaxDelaySec` 在 5.0 文档写的是 24 小时，这台 5.3.1 上是 259200（3 天）；升级前用 `mqadmin getBrokerConfig` 核对，别背文档。
- `messageDelayLevel`（18 档位）可以改，改了档位表就变了；老客户端仍按 `DELAY=1..18` 发。
- `DELAY` 越界（19 以上）：发送成功但消息被吞——broker 把它放进内部调度主题的对应队列，扫描器只扫 1–18 号队列（实测见 `raw-delayedge.txt` 与正文）。
