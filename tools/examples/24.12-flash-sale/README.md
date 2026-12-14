# 24.12 抢购下单：七步顺序的两种可跑版本

对应正文：[24.12 综合演练：抢购下单的顺序、补偿、对账](../../../v2/L1-分布式原理/24-分布式事务/24.12-综合演练-抢购下单.md)

## 原理版：先看状态怎么变

环境：本机 macOS arm64 / Go 1.27.1，远程 Ubuntu / Go 1.24.5；`go.mod` 钉 `go 1.21`，无第三方依赖。

```bash
cd tools/examples/24.12-flash-sale/principle
go vet ./...
go run . > ../raw/local-principle.txt
```

原理版故意用 Go `map` 表示「这一步做没做过」。它只回答顺序问题：次数 → 库存 → 支付 → 已售与历史；数据库、SQL、HTTP 超时都交给生产版。初始 `used=0, left=2, sold=0, hist=0`，五幕输入与真实回显见 [`raw/local-principle.txt`](raw/local-principle.txt)：

```text
o-1  DONE                               used=2 left=1 sold=1 hist=1
o-1  replay: skipped                    used=2 left=1 sold=1 hist=1
o-2  CANCELLED: times refunded          used=2 left=1 sold=1 hist=1
o-3  INIT: limit fail                   used=2 left=1 sold=1 hist=1
o-4  ROLLED_BACK: stock+times refunded  used=2 left=1 sold=1 hist=1
```

手算：初始库存 2。`o-1` 扣次数 2、扣库存 1、支付成功，得到 2/1/1/1；同一 `o-1` 重放被 `done` 挡住，四个数不变；`o-2` 库存不足，只把次数加回；`o-3` 限购失败，库存和次数都不动；`o-4` 支付失败，库存与次数都加回。本机与远程输出逐字一致，远程回显见 [`raw/remote-principle.txt`](raw/remote-principle.txt)。

## 生产版：真 MySQL + 真 HTTP 支付桩

环境：远程 MySQL 8.0.46（既有 `luban246-mysql` 容器，宿主端口 13346），本机交叉编译 `linux/amd64` 二进制后上传执行；支付方是程序内起的真实 `net/http` 服务，监听 `127.0.0.1:18112`。程序打印 `go` 版本为编译时的 Go 1.27.1。

前置：远程只需复用容器，本次只新建七张 `fs2412_` 表并写入实验行；没有删除任何既有容器、镜像、库、表或数据。口令从环境变量读入，不入库、不写日志：

```bash
cd tools/examples/24.12-flash-sale/production
go vet ./...
GOOS=linux GOARCH=amd64 go build -o /tmp/luban2412-prod-linux .
scp /tmp/luban2412-prod-linux <远端主机>:/tmp/luban2412-remote/production/run
ssh <远端主机> "LUBAN2412_DSN='<实验 DSN>' /tmp/luban2412-remote/production/run"
```

完整源码：[`production/main.go`](production/main.go)。七张表：`fs2412_orders`（订单与状态）、`fs2412_buycnt`（限购次数）、`fs2412_stock`（库存）、`fs2412_sold`（已售）、`fs2412_history`（购买历史）、`fs2412_events`（订单事件 / 支付成功事件）、`fs2412_actions`（按 `orderID + step` 的幂等栅栏）。

关键回显（完整版见 [`raw/remote-production.txt`](raw/remote-production.txt)）：

```text
ok2412       DONE               used=2 remaining=1 sold=1 written=1 actions=3 HTTP 200 PAID post=sold_rows=1 hist_rows=1
ok2412       DONE               used=2 remaining=1 sold=1 written=1 actions=3 replay post=sold_rows=0 hist_rows=0
ok2412       duplicate_create=Error 1062 (23000): Duplicate entry 'ok2412' for key 'fs2412_orders.PRIMARY'
nostock2412  CANCELLED          used=0 remaining=0 sold=1 written=0 actions=3 stock rows=0 -> undo times
limit2412    CANCELLED          used=2 remaining=2 sold=1 written=0 actions=1 limit rows=0
payfail2412  ROLLED_BACK        used=0 remaining=2 sold=1 written=0 actions=3 HTTP 402 FAILED
lostack2412  DONE               used=2 remaining=1 sold=2 written=1 actions=3 Get "http://127.0.0.1:18112/charge?order=lostack2412": context deadline exceeded query=HTTP 200 PAID post=sold_rows=1 hist_rows=1
unknown2412  PENDING_RECONCILE  used=2 remaining=1 sold=1 written=0 actions=1 HTTP 408 UNKNOWN query=HTTP 200 UNKNOWN
unknown2412  DONE               used=2 remaining=1 sold=2 written=1 actions=3 reconcile query=HTTP 200 PAID post=sold_rows=1 hist_rows=1
```

读法：

- `replay post=sold_rows=0 hist_rows=0` 是幂等栅栏生效：同一 `orderID` 重放「已售 +1 / 写历史」，两处都不再写第二遍。
- `duplicate_create` 是真 MySQL 唯一键报错 `Error 1062`，不是程序假装失败。
- `HTTP 402 FAILED` 是支付桩明确拒绝；`HTTP 408 UNKNOWN` 是终态未知，先挂 `PENDING_RECONCILE`，对账查到 `PAID` 后才推进到 `DONE`。
- `context deadline exceeded` 是真客户端超时：请求发出后回包丢了，但 /query 查到 `PAID`，所以能继续推进而不是误退库存。

每幕开始前用 `INSERT ... ON DUPLICATE KEY UPDATE` 把计数与状态钉回初值，不删任何数据，重复执行回显一致。
