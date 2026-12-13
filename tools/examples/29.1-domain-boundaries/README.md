# 29.1 领域、子域、限界上下文：可复跑示例

对应正文：[29.1 领域、子域、限界上下文](../../../v2/L2-架构风格/29-领域建模与边界/29.1-领域-子域-限界上下文.md)。

两件事各跑一遍：

1. **原理版**：一张共享 `products` 表的 20 个字段，到底被几个上下文真正用到？重叠度怎么算？（`go run .`）
2. **生产版**：目录和库存拆成两个进程、各自有自己的 `Product` 类型之后，成功、契约漂移、拒连、越界 import 分别长什么样？（`production/main.go`）

## 环境（版本钉死）

| 项 | 本机 | 远程复核 |
|---|---|---|
| Go | 1.27.1 darwin/arm64 | 1.24.5 linux/amd64 |
| 依赖 | 仅 Go 标准库 | 仅 Go 标准库 |
| 端口 | 38091 catalog、38092 inventory、38093 fallback | 同左，实测前均为空闲 |
| 远程目录 | 无 | 新建 `/tmp/luban291-OdAkmr`，只写入，未删除远程任何对象 |

## 一、原理版

```bash
cd tools/examples/29.1-domain-boundaries
go run .
```

真实输出：`raw/local-principle.txt`（本机）、`raw/linux-principle-and-env.txt`（远程，逐字一致）。

`data.go` 里的 20 个字段是电商商品表的用法示例；换成你自己的表，重新跑同一段代码就能得到你自己的共享内核大小。数字固定，不随机器漂。

## 二、生产版

```bash
cd tools/examples/29.1-domain-boundaries/production
go vet ./...
go build -o lab291 main.go

# 1 起两个独立进程（只监听回环）
./lab291 -mode catalog  -port 38091 > catalog.log 2>&1 & cpid=$!
./lab291 -mode inventory -port 38092 -catalog http://127.0.0.1:38091 > inv.log 2>&1 & ipid=$!
sleep 1

# 2 成功：库存通过 DTO + 防腐层拿到可售数
./lab291 -mode call -target 'http://127.0.0.1:38092/available?id=p1'

# 3 契约漂移：目录把 sale_price 改名，防腐层明确失败
curl --noproxy '*' -fsS 'http://127.0.0.1:38091/admin/rename?on=1'
./lab291 -mode call -target 'http://127.0.0.1:38092/available?id=p1'; echo rc=$?
curl --noproxy '*' -fsS 'http://127.0.0.1:38091/admin/rename?on=0'   # 可退：改回来

# 4 交易快照：下单后目录改价，快照不动
./lab291 -mode snapshot -catalog http://127.0.0.1:38091

# 5 拒连：停掉 catalog，库存明确报 502；再起一个带本地兜底的库存实例
kill $cpid 2>/dev/null || true
./lab291 -mode call -target 'http://127.0.0.1:38092/available?id=p1'; echo rc=$?
./lab291 -mode inventory -port 38093 -catalog http://127.0.0.1:1 -fallback > fb.log 2>&1 & fpid=$!
sleep 1
./lab291 -mode call -target 'http://127.0.0.1:38093/available?id=p1'

# 6 越界 import：另一个模块想直接 import 目录的 domain 包
(cd external && go build ./...)     # 期望：use of internal package ... not allowed

kill $fpid $ipid 2>/dev/null || true  # 只结束自己启动的进程
```

真实输出：`raw/local-production.txt`、`raw/linux-production.txt`、`raw/local-boundary-error.txt`。两端除时间戳与可执行文件路径外逐字一致。

## 会漂的东西

- 端口、时间戳、可执行文件路径会随环境变；判断依据是 `HTTP 200 / 502`、`available=8`、错报文案，不是这些外壳。
- `sale_price` / `price` 的价格数是演示数据（29900 / 39900 分），不是市场价。
- 越界 import 的报错行号是 `external/main.go:4`，改动示例文件后行号会变；错误类型（`use of internal package ... not allowed`）不变。

## 边界

- 生产版的两个进程跑在同一台机器的回环地址上；它演示的是「独立进程 + 网络边界 + 失败路径」，不是机房拓扑。
- 库存的 `OnHand/Locked` 是固定演示值，没有接真数据库；它证明的是翻译发生在一个地方、越界访问被挡住，不是库存算法。
- `external/` 是独立 module，通过 `replace` 指回本地；只用来验证 Go 的 `internal` 规则，不是推荐的项目布局。
- 远程只新建 `/tmp/luban291-OdAkmr` 并写入源码与二进制，只结束本示例自己启动的进程；未删除、停止或覆盖远程任何既有容器、镜像、文件与数据。
