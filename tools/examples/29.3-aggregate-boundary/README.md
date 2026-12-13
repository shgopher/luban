# 29.3 聚合与事务边界 · 可运行示例

对应章节：[29.3 聚合与事务边界](../../../v2/L2-架构风格/29-领域建模与边界/29.3-聚合与事务边界.md)

两层演示：

- `main.go`：原理版，纯 Go 标准库，不连数据库也能跑；版本号冲突 + 重试三步 + 单聚合写上限手算。
- `production/`：生产版，真实 MySQL 8.0.46（远程 Linux），四个模式分别复现静默覆盖、版本冲突、真行锁超时、跨聚合半成功，并提供 restore 与 dry-run 两条可退路径。
- `raw/`：本机与远程的真实回显，按模式分文件。

## 跑法

原理版（本机 macOS Apple M1 / Go 1.27，或远程 Linux / Go 1.24.5）：

```bash
cd tools/examples/29.3-aggregate-boundary
GO111MODULE=off go run main.go
```

生产版前置：远程 Linux 已装 Docker；端口 56389 空闲。只新建名为 `luban293-mysql` 的容器，不删除任何既有对象。

```bash
docker run -d --name luban293-mysql \
  -e MYSQL_ROOT_PASSWORD=luban293 \
  -p 56389:3306 docker.m.daocloud.io/library/mysql:8.0.46
timeout 120 bash -c 'until docker exec luban293-mysql mysql -uroot -pluban293 \
  -e "SELECT VERSION()" >/dev/null 2>&1; do sleep 2; done'

cd production
GOFLAGS=-mod=mod GOPROXY=off go run . setup          # 建表并写入种子
GOFLAGS=-mod=mod GOPROXY=off go run . -mode lost     # 无版本号：静默覆盖
GOFLAGS=-mod=mod GOPROXY=off go run . -mode guard    # 有版本号：冲突 + 三步重试
GOFLAGS=-mod=mod GOPROXY=off go run . -mode lock     # 真行锁 + 2 秒锁等待超时
GOFLAGS=-mod=mod GOPROXY=off go run . -mode boundary # 同事务成功 / 跨聚合半成功 + 补偿
GOFLAGS=-mod=mod GOPROXY=off go run . -mode restore  # 幂等复位，不删行
GOFLAGS=-mod=mod GOPROXY=off go run . -dry-run       # 只打印 SQL，不连库不写入
```

依赖版本钉死：`mysql:8.0.46`、`github.com/go-sql-driver/mysql v1.9.3`、`filippo.io/edwards25519 v1.1.0`（驱动间接依赖）。远程 Go 1.24.5 / x86_64；本机 Go 1.27 / Apple M1。

## 真实输出（节选，完整版见 raw/）

原理版本机与远程逐字一致：

```text
两个命令都读到：v1，总价 129 元
cmd1 写回 expect=1, total=159 -> OK，当前 v2
cmd2 写回 expect=1, total=129 -> 版本冲突：期望 v1，实际 v2
重试：重新读到 v2，保留 cmd1 的总价 159 -> OK，当前 v3
```

生产版真实回显（远程 Linux，MySQL 8.0.46）：

```text
=== MODE=lost ===
cmd1 UPDATE total=159 -> RowsAffected=1（没有版本条件，静默成功）
cmd2 UPDATE total=129（旧快照）, status=cancelled -> RowsAffected=1
结果：id=ord-1001 total=129 version=1 status=cancelled
=== MODE=guard ===
cmd1 WHERE version=1 -> RowsAffected=1
cmd2 WHERE version=1 -> RowsAffected=0（0 = 冲突，被挡住）
重试 WHERE version=2 -> RowsAffected=1
结果：id=ord-1001 total=159 version=3 status=cancelled
=== MODE=lock ===
tx2 等锁 2.00s -> Error 1205 (HY000): Lock wait timeout exceeded; try restarting transaction
tx1 持锁 2.11s 后提交；tx2 true
单聚合写上限 = 1 / 2.11s = 0.48 写/秒；开 100 个连接仍是 0.48
=== MODE=boundary ===
跨聚合：订单状态已提交为 paying；库存扣 11 件 RowsAffected=0，库存仍为 10
补偿前：id=ord-1001 total=159 version=3 status=paying
补偿后：id=ord-1001 total=159 version=4 status=pending
```

## 浮动说明与范围

- `lock` 模式的持锁时长与倒数第二个小数会随机浮动（这次是 2.11 秒 / 0.48 写/秒）；`1 / 事务时长` 的关系不变。其它模式的输出逐字可复现。
- 生产版只写 `luban293` 库里自建的 `orders` / `order_lines` / `stock` 三张表；种子复位用 `INSERT ... ON DUPLICATE KEY UPDATE`，没有 DROP、DELETE，也没有删除远程任何既有容器、镜像、目录或文件。
- 未验证：多节点 MySQL 集群下的跨库事务行为（缺集群环境），本节只测单库本地事务与行锁。
- 收工不需要删对象：停掉这次新建的容器即可；再次运行按上面命令重新建容器。
