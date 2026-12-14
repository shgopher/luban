# 19.3 范围分区：路由、分裂与写入热点（可运行复现）

对应正文：[19.3 范围分区](../../../v2/L1-分布式原理/19-数据分区/19.3-范围分区.md)

这一个示例区放两层演示，两层各自能独立跑、独立回答一个问题。

## 原理版（根目录 `main.go`）

纯 Go 整数实现「有序 key → 二分定位分片 → 范围扫描 → 分裂 → 写入分布」，无外部依赖、无随机数，回答「它怎么动」：

| 演示 | 输入 | 真实结果 |
|---|---|---|
| 点查 | `key=600000` | 二分命中 shard 2 |
| 范围查 | `[100000, 300000)` | 只扫 shard 0、1 两片 |
| 分裂 | shard 1 在 375000 处一分为二 | `key=400000` 从 shard 1 移到 shard 2 |
| 写分布 | 连续 1 万次单调写 | `[0 0 0 10000]`，全落最后一片 |
| 加盐 | 同样 1 万次写，`key%4` | `[2500 2500 2500 2500]`，写均匀但范围查询要 fan-out |

```bash
cd tools/examples/19.3-range-partition
go run .
```

输出见 `raw.txt`（本机 Go 1.27.1 / darwin）与 `raw-remote.txt`（远程 Go 1.24.5 / linux），两端 `diff` 逐字一致。

## 生产版（`production/`）

真实 MySQL 8.0.46 `PARTITION BY RANGE`，回答「上生产怎么接」：分区裁剪（`EXPLAIN` 的 `partitions` 列）、单调写集中、`REORGANIZE PARTITION` 在线分裂、`DROP PARTITION` 归档，以及两条真实失败路径。见 [production/README.md](production/README.md)。

```bash
cd tools/examples/19.3-range-partition/production
docker run -d --name luban231-mysql-range -e MYSQL_ROOT_PASSWORD=luban123 -e MYSQL_DATABASE=luban_range mysql:8.0.46
# 等就绪
docker exec -i luban231-mysql-range mysql -uroot -pluban123 luban_range < demo.sql
docker exec -i luban231-mysql-range mysql --force -uroot -pluban123 luban_range < failures.sql
```

## 假设与边界

- 原理版用固定的 4 片边界，分裂后数组就地变化；它演示路由逻辑，不是完整存储引擎。
- 生产版 MySQL 8.0.46 的 `EXPLAIN` 已用 `partitions` 列取代旧的 `EXPLAIN PARTITIONS` 语法。
- 两端交叉验证：本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 输出逐字一致；MySQL 8.0.46 两端 SQL 回显一致。
