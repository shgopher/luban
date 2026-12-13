# 29.4 领域事件 · 示例区

对应正文：[29.4 领域事件](../../v2/L2-架构风格/29-领域建模与边界/29.4-领域事件.md)

两层演示分开跑：原理版只用 Go 标准库，在内存里走一遍「状态与事件同库落库 → relay 投递失败 → 重试 → 消费端幂等」；生产版连真 MySQL 8.0.46 与真 Redis 7.4.1 Stream，验证同事务写入、投递失败、ack 前崩溃后的重投以及可退路径。

## 目录

- `principle/main.go`：纯标准库，固定时钟与事件 ID，无需任何外部组件。
- `production/main.go`：真 MySQL + 真 Redis Stream；只创建/写入自己的库表与 Stream，不做删除。
- `raw/local-principle-raw.txt`：本机 macOS / Go 1.27.1 的原理版回显。
- `raw/local-production-raw.txt`：本机生产版九组回显（含真实退出码）。
- `raw/remote-raw.txt`：远程 Linux / Go 1.24.5 的原理版与生产版回显；原理版与本机逐字一致。

## 跑法

```bash
# 原理版：不需要任何组件
go run ./principle

# 生产版：本机与远程都可用的容器（端口选 33394 / 56394，避免与别的实验冲突）
docker run -d --name luban294-mysql -e MYSQL_ROOT_PASSWORD=lab303pass -p 33394:3306 \
  docker.m.daocloud.io/library/mysql:8.0.46
docker run -d --name luban294-redis -p 56394:6379 redis:7.4.1-alpine
docker exec luban294-mysql mysql -uroot -plab303pass -e 'CREATE DATABASE IF NOT EXISTS lab294;'

go build -o lab294 ./production
./lab294 -mode state
./lab294 -mode place
./lab294 -mode fail-redis              # relay 连不上 MQ：pending 保留，退出码 2
./lab294 -mode relay                   # 真 XADD 到 Stream，再把 outbox 标记 sent=1
./lab294 -mode consume-noack           # 处理成功但在 ack 前“崩溃”
./lab294 -mode redeliver               # 同一条消息重投，幂等跳过并 XACK
./lab294 -mode state
./lab294 -mode fail-mysql              # DSN 端口错：connection refused，退出码 2
./lab294 -mode rollback-tx             # 事务回滚，行数不变，不删除任何对象
./lab294 -mode dry-run                 # 只打印 SQL，不连接数据库
```

远程复跑：把 `go.mod`、`go.sum`、`principle/`、`production/` 拷到 `/root/luban294-294/`，`go build -o lab294 ./production` 后执行同一组命令。远程只新建容器 `luban294-mysql` / `luban294-redis`、库 `lab294` 与目录 `/root/luban294-294/`；未删除、停止或覆盖任何已有远程对象。

## 浮动说明

- Redis Stream 的 `stream_id` 由 Redis 按当前时间生成，每次跑都不同；正文只引用本机那次 `1797144893635-0`，远程是 `1797144968363-0`，其余字段逐字一致。
- 事件时间、事件 ID、订单号固定在代码里，便于本机与远程对拍；真实系统里它们来自业务时钟与发号器。
- `processed=1` 是幂等表里的行数，不是处理次数；重投被跳过时它不会增长。
