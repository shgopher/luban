# 36.6-cutover-consistency：切换时数据一致性的两层演示

[36.6 切换时的数据一致性](../../../v2/L3-质量属性/36-灾备/36.6-切换时的数据一致性.md) 的配套程序，分两层：

- **原理版** `main.go`：纯 Go 标准库，模拟四种策略（异步 / 异步+fencing / 严格多数派 / 半同步降级）在同一场故障下的丢失、冲突、被拒条数。不依赖任何外部组件。
- **生产版** `production/`：真 MySQL 8.0.46（go-sql-driver/mysql v1.9.3），建 `fence` 表存 epoch，用事务里的条件判断演示"旧主写不进去"，再跑位点读取、双主冲突、错误密码、可退四条路径。

## 跑法

```bash
# 原理版：不需要外部依赖
cd tools/examples/36.6-cutover-consistency
GO111MODULE=off go run main.go          # 输出见 raw/raw.txt
GO111MODULE=off go vet main.go

# 生产版：先起 MySQL 容器，再跑 Go 程序
docker run -d --rm --name luban366-mysql \
  -e MYSQL_ROOT_PASSWORD=Luban366Root -e MYSQL_DATABASE=cutover \
  -p 13396:3306 docker.m.daocloud.io/library/mysql:8.0.46
# 等就绪：mysql -h127.0.0.1 -P13396 -uroot -pLuban366Root -e 'SELECT 1'
cd production
LUBAN366_DSN='root:Luban366Root@tcp(127.0.0.1:13396)/cutover' \
  GOFLAGS=-mod=mod go run .             # 输出见 raw/raw-production.txt
```

环境：go1.27.1 darwin/arm64，macOS 15.6；MySQL 8.0.46 容器（端口 13396）。原始回显在 `raw/`：`raw.txt`（原理版）、`raw-production.txt`（生产版）、`raw-mysql.txt`（位点/半同步/校验命令）。

## 真实输出（原理版）

```text
策略                             丢失条数       冲突条数        被拒写条数       双主窗口
异步复制，无 fencing           850000     300000            0       60s
异步复制 + epoch fencing       550000          0       300000        0s
半同步（严格多数派）                0          0       750000        0s
半同步（10s 后降级异步）       700000     300000        50000       60s

异步复制的真实 RPO = 滞后 20s + 检测 30s + 决策 30s + 提升 30s = 110s
按 5000 TPS 算，这段时间的写入是 550000 条 —— 它们都被旧主确认过
```

## 真实输出（生产版关键片段）

```text
== 提升新主：epoch 7 -> 8 ==
UPDATE 影响行数=1，fence 现在 epoch=8

== 旧主仍活着、拿着 epoch=7 继续写 ==
REJECT(writer epoch=7 < stored epoch=8) 写入被存储层拒绝，未落地 id=2

== 新主拿 epoch=8 写入成功 ==
OK 写入 id=3 epoch=8 note=new-master

== 失败路径二：错误密码连不上 ==
连不上: Error 1045 (28000): Access denied for user 'root'@'192.168.65.1' (using password: YES)

== 可退：把 epoch 改回 7，旧主重新可写（回滚切换）==
fence 回退后 epoch: 7
OK 写入 id=4 epoch=7 note=rollback-old-master
```

## 哪些是假设，哪些是实测

| 项 | 性质 | 说明 |
|---|---|---|
| 滞后 20s / 检测 30s / 决策 30s / 提升 30s / 5000 TPS | **假设** | 改常数，四行结论的数量级不变；不是任何生产系统的实测值 |
| 85 万 / 55 万 / 30 万 / 75 万条 | 由上面假设**推导** | 原理版程序逐行算出来，可复跑；不是实测 |
| MySQL 8.0.46 / 半同步默认 10000ms / 位点 `binlog.000002:3557→3857` | **实测** | 真容器跑出来，`raw/raw-mysql.txt` 有原始回显 |
| epoch fencing 的生产实现 | **演示** | 用事务 + `fence` 表的条件更新近似存储层拒绝；真实系统用 Raft term / 存储层 lease |

> 生产版演示的是"存储层按 epoch 拒绝"这个判据本身，不是一套可直接上线的切换系统：没有真的两个机房、没有真的 binlog 补放、GTID 模式未开启（`@@global.gtid_executed` 为空，位点用 `SHOW MASTER STATUS` 的 binlog file+pos 代替）。
