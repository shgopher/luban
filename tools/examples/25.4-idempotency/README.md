# 25.4 幂等设计与去重：示例区

对应书稿：[25.4 幂等设计与去重](../../../v2/L1-分布式原理/25-并发、冲突与幂等/25.4-幂等设计与去重.md)。

两层演示分开：

- `principle/main.go`：不依赖数据库和 Redis，用原子比较交换演示「键 → 唯一裁决 → 结果」闭环。
- `production/main.go`：真实 PostgreSQL 16.4 上把占位、业务、结果放进同一个事务；另有 Redis 7.4.1 令牌的一次性消费与失败路径。

## 原理版

前置：Go 1.20+（本机实测 go1.27.1 darwin/arm64）。无需外部依赖。

```bash
cd principle
go run main.go | tee raw.txt
```

真实回显（`raw.txt`）：

```text
同一把键：100 个请求，胜出 1 次，余额 990，重试看到「OK: 扣款 10（本键首次）」
每次新键：100 个请求，胜出 100 次，余额 0，最后一次看到「OK: 扣款 10（本键首次）」
```

手算：两种场景都从 1000 分开始，每次扣 10 分。复用同一个键时只有一个请求能进入，余额 1000−10=990；每次生成新键时 100 个请求都进入，余额 1000−100×10=0。输出与手算一致。

## 生产版：PostgreSQL

前置：Docker；`postgres:16.4` 镜像；Go 1.24+。本次实测在远程 Linux `go version go1.24.5 linux/amd64`，容器 `postgres:16.4`，映射端口 55432。容器与数据保留，未做删除。

```bash
# 远程服务器（示例，按自己的环境改端口和密码）
docker run -d --name luban254-pg \
  -e POSTGRES_PASSWORD=luban254pass -e POSTGRES_DB=idemodb \
  -p 55432:5432 postgres:16.4

# 初始化：CREATE TABLE IF NOT EXISTS，重复执行不会丢数据
docker exec -i luban254-pg psql -U postgres -d idemodb < production/schema.sql

cd production
export IDEM_DB_DSN='postgres://postgres:luban254pass@127.0.0.1:55432/idemodb?sslmode=disable'
export IDEM_USER=u-2

go run . order-9601/PAY h1 10       # 首次：扣 10，余额 990
go run . order-9601/PAY h1 10       # 同键重放：返回首次结果
go run . order-9602/PAY h1 10       # 另一笔业务：余额 980
go run . order-9601/PAY h2 10       # 同键不同参数：409
go run . order-9997/PAY h1 100000   # 余额不足：FAILED
go run . order-9997/PAY h1 100000   # 失败键重试：返回首次错误
IDEM_DRY_RUN=1 go run . order-9603/PAY h1 10   # 上线前 dry-run，不写库
```

真实回显（`production/raw.txt`，u-2 初始余额 1000 分）：

```text
go version go1.24.5 linux/amd64 / postgres:16.4 / user=u-2 初始余额 1000 分
200 首次执行：OK: 扣款 10 分，余额 990（status=DONE）
200 重复请求返回首次结果：OK: 扣款 10 分，余额 990
200 首次执行：OK: 扣款 10 分，余额 980（status=DONE）
409 同键不同参数：首次 hash=h1，本次 hash=h2
422 首次执行：REJECTED: 余额不足（status=FAILED）
422 重复请求返回首次结果：REJECTED: 余额不足
DRY-RUN 不写库：key=order-9603/PAY hash=h1 amount=10；将执行 INSERT idempotency(PENDING) → UPDATE accounts → UPDATE idempotency(DONE) → COMMIT
```

## 生产版：Redis 令牌

前置：容器 `redis:7.4.1`，映射端口 56379。本次实测 Redis 版本回显 7.4.1。

```bash
docker cp production/once.lua luban254-redis:/tmp/once.lua
docker exec luban254-redis sh -c \
  'redis-cli SET tok:demo 1 EX 3600; redis-cli TTL tok:demo; \
   redis-cli --eval /tmp/once.lua tok:demo; \
   redis-cli --eval /tmp/once.lua tok:demo; \
   redis-cli --eval /tmp/once.lua tok:never'
```

真实回显（`production/redis-raw.txt`）：

```text
redis-server 7.4.1
OK
3600
ok
replay
missing
      1 ok
    199 replay
```

最后两行来自同一容器里 `seq 1 200 | xargs -P 50 -I{} redis-cli --eval /tmp/once.lua tok:race`：200 个并发请求，恰好 1 个 `ok`、199 个 `replay`。

令牌消费后业务失败的真实回显（`production/redis-fail-raw.txt`，故意用错误 DSN 让 DB 连接失败）：

```text
token 第一次：ok
500 开启事务失败：dial tcp 127.0.0.1:1: connect: connection refused
token 重试：replay
```

结论：令牌是一次性挡板，不能替数据库做最终裁决。

## 浮动说明

- 并发测试里 `ok` 必然只有 1 个，但「哪一个请求赢」是随机的；输出按 `ok`/`replay` 计数后稳定。
- Redis TTL 显示为 3600 是在刚写入后立刻读取；跑得慢会看到更小的整数。
- 余额数字取决于账号初始值与之前是否跑过其他 key。要复现本文数字，用 `IDEM_USER=u-2` 且首次运行 `order-9601/PAY` 这组键；重跑请换新的账户和新键，不要删表。
