# 43.6 可靠投递与幂等消费：实测包

生产版闭环实验：Kafka 3.7.0（KRaft 单节点）+ Redis 7 + MySQL 8.0，把正文里的每个数字都跑出来。

## 目录

- `principle/` 原理版：纯 Go 模拟，不依赖任何中间件，跑出位点/去重/重试四种策略的对照表（输出留存 `raw-principle.txt`）。
- `mq/` 生产版：一个二进制三种模式（produce / consume / race），把同样的实验在真组件上跑一遍。
- `run-prod.sh` 生产版一键复跑脚本（7 个实验，输出留存 `raw-prod.txt`）。
- `raw-race.txt` 实验 5（原子性）的修正版留存：先查再插的写入用普通 SET 才是事故写法。

## 前置环境

三个容器（脚本头部有完整 `docker run` 命令）：

| 组件 | 版本 | 地址 | 容器名 |
|---|---|---|---|
| Kafka | 3.7.0（KRaft） | 127.0.0.1:19096 | luban436-kafka |
| MySQL | 8.0 | 127.0.0.1:13317（root/luban432，库 luban432） | luban432-mysql |
| Redis | 7.x | 127.0.0.1:16379 | luban436-redis |

## 复跑

```bash
# 原理版（无依赖）
go run ./principle

# 生产版全套（约 5 分钟；每轮建新 topic/新消费组、清表，可反复跑）
./run-prod.sh
```

## mq 的开关与正文对应关系

| 开关 | 对应正文概念 |
|---|---|
| `-commit-every` + `-crash-at` | 位点提交时机 → 崩溃后丢还是重（实验 1） |
| `-dedup redis`（SETNX）/ `-dedup mysql`（唯一键） | 原子去重位（实验 2、4） |
| `-keygen consumer` | 去重键生成错误的经典事故（实验 3） |
| `-mode race` | 并发下「先查再插」的检查-写入缝隙（实验 5） |
| `-max-retry 0` vs `-max-retry 3` | 毒消息卡分区 vs 死信队列（实验 6） |
| `-timeout` | 单条处理超时预算（实验 7） |

## 踩过的环境坑（复跑前先看）

1. **franz-go 的 `PollFetches` 空轮询永不返回**（源码 `source.go`：只有含数据或错误的 fetch 才唤醒 poller）。所以「多久没新消息就退出」必须给每次 poll 挂超时 context 实现，不能靠数空轮询。
2. **死信 topic 必须显式创建**（broker 未开自动建 topic 时，写死信会报 `UNKNOWN_TOPIC_OR_PARTITION` 并触发 producer 内部重试，把消费者卡住）。
3. **实验之间要清 Redis**（`flushdb`）：`dedupe:evt-0001` 这类键 TTL 24h，残留键会让后面的实验「去重跳过」虚高。
4. 本机 curl/脚本不要走代理隧道（`--noproxy '*'`）。
