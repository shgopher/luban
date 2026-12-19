# 66.2-delivery：消息可靠投递与离线

[66.2 消息可靠投递与离线](../../../v2/L4-组件与技术/66-即时通信与音视频/66.2-消息可靠投递与离线.md) 的配套代码（Go + Redis + MySQL）。

## 原理版（只靠标准库，20–40 行）

```bash
cd tools/examples/66.2-delivery/principle
go run main.go
```

对应正文「原理版：幂等键与连续前缀游标」。期望输出见 `raw/principle.txt`。

## 生产版（真实 Redis 7.4 + MySQL 8.4）

```bash
# 1) 起 Redis（端口 16382）与 MySQL（端口 13306）后：
cd tools/examples/66.2-delivery/code
go mod download
go run ./inbox          # 实验 C：离线收件箱与分页成本
go run ./ackstrategy    # 实验 B：下行 ACK 策略对比
go run ./relay          # 实验 A：五段接力
```

`code/redis/verify.sh` 验证上行幂等（重复 client_msg_id 返回同一条 m-1）；`code/mysql/schema.sql` 是
消息表/回执表/离线收件箱表 DDL，`code/mysql/run.sh` 演示唯一索引与「先查再插」的并发差别。
本节在远程 Ubuntu 24.04（Docker 29.10.2：Redis 7.4.1、MySQL 8.4.3、Go 1.24.13）上的回显见
`raw/remote-docker-verify-2026-12-18.txt`。
