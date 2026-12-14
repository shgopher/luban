# 26.5 六边形架构 · 可复跑示例

对应：[26.5 六边形架构](../../v2/L2-架构风格/26-分层与依赖/26.5-六边形架构.md)。

两层演示：

- `core/core.go`：应用核心，定义 `OrderRepo` / `EventBus` / `Clock` 三个端口和 `CancelOrder.Handle`，不 import HTTP、GORM、Kafka。这一份源码被原理版与生产版**同时 import**，是「换出口核心不动」的物理证据。
- `principle/`：原理版，内存出口 + `httptest` 假 HTTP，一个文件看懂两侧适配器怎么翻译；输出在 `raw/local-principle.txt`、`raw/remote-principle.txt`。
- `production/`：生产版，真实 MySQL 8.0.46 + GORM v1.31.2 出口 + 真 `net/http` 服务 + CLI 入口；`production/run-demo.sh` 串起成功、业务规则、幂等、连不上库、空原因、错方法的真实回显。

## 跑法

```bash
cd tools/examples/26.5-hexagonal-architecture

# 原理版：不依赖任何外部组件
go run ./principle

# 生产版（本机）：先起 MySQL 容器
docker run -d --name luban265-mysql -e MYSQL_ROOT_PASSWORD=hex265_pwd \
  -p 56397:3306 mysql:8.0.46 \
  --character-set-server=utf8mb4 --collation-server=utf8mb4_unicode_ci

# 生产版（本机与远程同法）：OUT 指定回显文件
OUT=../raw/local.txt bash production/run-demo.sh

# 只跑单个入口
go build -o /tmp/hex265-prod ./production
/tmp/hex265-prod -dsn 'root:hex265_pwd@tcp(127.0.0.1:56397)/luban265?parseTime=True' \
  -addr :18065 -mode serve
/tmp/hex265-prod -dsn 'root:hex265_pwd@tcp(127.0.0.1:56397)/luban265?parseTime=True' \
  -mode cli -args 'O3 重复下单'
```

前置：Go 1.21+（本机实测 1.27.1，远程实测 1.24.5）、`mysql` 客户端、`curl`、回环端口 18065 与 56397。`go.mod` 钉死 `gorm.io/gorm v1.31.2`、`gorm.io/driver/mysql v1.6.0`。

## 真实输出要点

原理版两端逐字一致：

```text
HTTP /orders/O1/cancel      -> 200 {"order_id":"O1","status":"CANCELLED"}
HTTP /orders/O2/cancel      -> 409 {"error":"已发货，不能取消"}
HTTP /orders/O9/cancel      -> 404 {"error":"订单不存在: O9"}
HTTP /orders/O1/cancel      -> 200 {"order_id":"O1","status":"CANCELLED"}
CLI O3 -> ok
最终：O1=CANCELLED O3=CANCELLED（O3 版本号 1）
```

生产版两端除 PID 与绝对路径外逐字一致，关键回显：

```text
POST /orders/O1/cancel -> HTTP=200 {"order_id":"O1","status":"CANCELLED"}
POST /orders/O2/cancel -> HTTP=409 {"error":"已发货，不能取消"}
POST /orders/O9/cancel -> HTTP=404 {"error":"订单不存在: O9"}
CLI O3 -> CANCELLED version=1
empty_dsn: DSN_EMPTY：无法连接数据库（这是故意的失败路径） (rc=2)
bad_port:  OPEN_FAIL: dial tcp 127.0.0.1:1: connect: connection refused (rc=2)
empty_reason -> HTTP=400 {"error":"取消原因不能为空"}
GET -> HTTP=405 {"error":"只支持 POST"}
```

跨入口、跨出口共用同一份 `core/core.go`：原理版注入 `memoryRepo`，生产版注入 `gormOrderRepo`，`CancelOrder.Handle` 一行未改。

## 失败路径与可退

| 场景 | 真实回显 | 在哪一层被拦 |
|---|---|---|
| 已发货取消 | 409 `已发货，不能取消` | 核心的 `Handle` |
| 订单不存在 | 404 `订单不存在: O9` | 核心 → 端口 → MySQL 适配器翻译 |
| 取消原因为空 | 400 `取消原因不能为空` | 核心 |
| HTTP 方法不对 | 405 `只支持 POST` | HTTP 适配器 |
| 空 DSN | `DSN_EMPTY`，rc=2 | 组装点启动检查 |
| 端口连不上 | `OPEN_FAIL: dial tcp ... connection refused`，rc=2 | GORM 打开连接时 |
| 重复取消 O1 | 200，outbox 不新增第二条事件 | 核心的幂等判断 |

可退：脚本只 `DROP` 自己创建的 `luban265.orders` 与 `luban265.outbox` 两张表，只 `kill` 自己启动的服务 PID；MySQL 容器、镜像与其它库表一律不动。需要彻底回退到内存出口时，把组装点换回 `principle` 的 `memoryRepo` 即可（核心不变）。

## 远程对拍

远程 Linux（Go 1.24.5 / MySQL 8.0.46）已跑同一份脚本：

```bash
scp -r 26.5-hexagonal-architecture/ root@<host>:/tmp/luban265-20261213/
ssh root@<host> 'cd /tmp/luban265-20261213/26.5-hexagonal-architecture && \
  OUT=../remote.txt bash production/run-demo.sh && go run ./principle > ../remote-principle.txt'
```

`raw/remote.txt`、`raw/remote-principle.txt` 为真实回显；两份 production 输出归一化 PID 与绝对路径后逐字一致，principle 输出逐字一致。

## 漂移说明

- outbox 的 `at` 是系统时钟，真实运行必然不同；脚本用 `JSON_SET(payload, '$.at', 'TS')` 归一化后再打印，避免伪造固定时间。
- 原理版用 `fixedClock` 钉死在 2026-10-24，只为让手算表与输出对得上，不代表生产行为。
- PID、绝对路径、MySQL 连接警告随环境变化；判据是退出码与状态码，不是具体数值。
