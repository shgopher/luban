# 32.1 CQRS：两套模型 + 一条同步链路

两层演示用同一组订单状态（`o1: placed → paid`），都在 macOS arm64 / Go 1.27.1 上实跑过。

- 原理版 `principle/main.go`：只用 Go 标准库的 slice 和 map，演示写侧扫事件、读侧查投影、落后两条时的读己之写问题，以及 20 万事件的查询形状差距。`go run .` 的真实回显在 `raw/principle-raw.txt`。
- 生产版 `production/main.go`：真连 MySQL 8.0.46，写侧 `orders + outbox` 同事务，读侧 `order_view + projector_offset`，投影用覆盖式 upsert；演示滞后读、回退读主表、重复投递幂等。`go run .` 的真实回显在 `raw/production-raw.txt`。

## 跑法

```bash
# 原理版（无需任何外部组件）
cd principle && go run . && go vet ./...
```

生产版先起一个本机 MySQL（镜像钉死，端口可改，改端口时同步设置 `LUBAN321_MYSQL_PORT`）：

```bash
docker run -d --rm --name luban321-mysql \
  -e MYSQL_ROOT_PASSWORD=root -p 13306:3306 \
  docker.m.daocloud.io/library/mysql:8.0.46
# 等就绪（看到 mysqld is alive 即可）
docker exec luban321-mysql mysqladmin ping -h 127.0.0.1 -uroot -proot

cd production
go mod tidy              # 首次拉 github.com/go-sql-driver/mysql v1.11.0
go run . init
go run . place o1 100
go run . pay o1
go run . query o1              # 投影未启动：NOT_PROJECTED，lag=2
go run . query o1 --consistent # 回退直读写表：paid
go run . project               # projected events=2 offset=2
go run . query o1              # paid, lag=0
go run . replay 1              # 重复投递：覆盖式 upsert，行内容不变
go run . query o1
go vet ./...
```

可读回退路径：`query <id> --consistent`（写后短窗直读写表）；生产上可换成「灰度开关关掉读模型、全部查写库」。用完停止自己起的容器：`docker stop luban321-mysql`（带 `--rm`，停止即清理，不影响其他 chapter 的容器）。

## 浮动说明

- 原理版第 4、5 行的耗时是本机实测：macOS arm64 / Go 1.27.1，同一命令重跑会漂（实测扫 20 万事件在 0.28–0.70ms 之间，单次读预聚合计数在 3–8ns 量级）。**比值量级稳定，具体数字会漂**；`raw/principle-raw.txt` 是文中引用那一次的真实回显。
- 生产版数字来自真实 MySQL：`outbox.seq` 自增值、位点、lag 都是确定值；时序不同不会改变状态结论。重跑前用 `go run . init` 建表；若库里已有旧数据，换一个 `--name` 容器或从干净容器开始，**不要删除其他实验的容器/镜像/数据**。
- 依赖钉死：Go 1.27.1、`github.com/go-sql-driver/mysql v1.11.0`、MySQL 镜像 `docker.m.daocloud.io/library/mysql:8.0.46`。端口/密码可分别用 `LUBAN321_MYSQL_PORT`、`LUBAN321_MYSQL_PASSWORD` 覆盖。
