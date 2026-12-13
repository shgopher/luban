# 32.5 投影与重建：两层演示

对应 [32.5 投影与重建](../../../v2/L2-架构风格/32-数据模式/32.5-投影与重建.md)。两层都用同一组订单事件（`o1: placed → paid`、`o2: placed → paid`）。

- 原理版 `principle/main.go`：只用 Go 标准库，把 4 条事件折叠成两行投影；覆盖式 `total = amount` 让重放两次结果一致，累加版 `total += amount` 重放就翻倍。无外部组件。
- 生产版 `production/main.go`：真连 PostgreSQL 16.4，演示覆盖式 upsert、`projector_offset` 位点、重复投递、漂移对账、位点写错、影子表重建、原子切换与回滚。
- 成本模型 [../32.5-rebuild-cost/README.md](../32.5-rebuild-cost/README.md)：全量 vs 增量的交叉点，纯算术，无 I/O。

## 跑法：原理版（本机或远程 Linux 均可）

```bash
cd principle
go run .
go vet ./...
```

真实回显在 `raw/principle-raw.txt`。本机 macOS arm64 / Go 1.24.5 与远程 Ubuntu 24.04 / Go 1.24.5 输出逐字一致。

## 跑法：生产版（远程 Linux，PostgreSQL 16.4）

在远程服务器起一个本演示专用的容器；不会删任何已有容器，端口不与现有实验冲突：

```bash
docker run -d --rm --name luban325-pg \
  -e POSTGRES_PASSWORD=luban325 -e POSTGRES_DB=luban325 \
  -p 15433:5432 postgres:16.4
# 等就绪
docker exec luban325-pg pg_isready -U postgres -d luban325

cd production
go mod tidy                 # 首次拉 github.com/lib/pq v1.10.9
go run . init
go run . seed
go run . project            # from_seq=0，按位点投影
go run . verify             # OK
go run . replay             # 重复投递 seq 1..4
go run . verify
go run . drift              # 注入读侧多 50 的漂移
go run . verify             # MISMATCH
go run . setoffset 99       # 模拟位点写错
go run . project            # events=0，修不到坏行
go run . verify             # 仍 MISMATCH
go run . setoffset 0        # 修正位点
go run . project            # 增量重放修好
go run . verify             # OK
go run . rebuild            # 影子表从 0 重放到 until_seq
go run . promote            # 原子切换，旧表留作 order_view_old
go run . verify
go run . drift && go run . rebuild && go run . promote && go run . rollback && go run . verify
go vet ./...
```

完整回显在 `raw/production-raw.txt`。用完可 `docker stop luban325-pg`（带 `--rm`，停止即清理自己的容器；不要碰其他 chapter 的容器）。

## 跑法：成本模型

```bash
cd ../32.5-rebuild-cost
python3 rebuild_cost.py
```

远程 Ubuntu 24.04 / Python 3.12.3 回显在 `raw/cost-linux-raw.txt`；本机 macOS 15.6 / Python 3.14.8 回显一致。

## 浮动说明与边界

- 原理版输出是确定值，同一组事件重跑不变。
- 生产版 `version` 数字会随重放次数增长（`version=+1`），**总额与状态不变**，这正是幂等的含义：`verify` 只比状态和总额。影子表重建把 `version` 重置为 1。
- 成本模型的 `N / c_full / c_inc / S / V` 是参数假设，不是实测基准；文中给出换成自己系统数字的测法。机器单价、写入速率同理。
- 依赖钉死：Go 1.24.5、`github.com/lib/pq v1.10.9`、PostgreSQL 镜像 `postgres:16.4`。
- 演示只写自己的 `luban325` 库表，不删库、不删容器、不动远程其他数据。
