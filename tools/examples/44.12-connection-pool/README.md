# 44.12 连接池 示例区

对应正文：[44.12 连接池](../../../v2/L4-组件与技术/44-数据库/44.12-连接池.md)

两层演示：

- **原理版** `code/principle.go`：不连数据库的排队仿真，把“池大小 → 等待/超时”的规律算出来。
- **生产版** `code/pool.go`：真实 `database/sql` + `github.com/go-sql-driver/mysql v1.9.3` 连 MySQL 8.0.46，逐个拧四个旋钮。
- **搭桥版** `gormcheck/main.go`（远程 `/root/luban4412/gormcheck/`）：GORM `gdb.DB()` 拿到底层 `*sql.DB` 配池。

## 真实回显

- `raw/01-pool-experiments.txt`：环境版本、建连成本、池大小扫描、池耗尽、连接泄漏。
- `raw/02-stale-quota-gorm.txt`：失效连接（bad/fixed）、数据库配额 ERROR 1040、GORM 搭桥输出。

## 跑法

生产版需要一台 MySQL 8.0.46（`wait_timeout=8`，普通用户 `pooluser`，`max_connections` 可调）。本机用 Docker：

```bash
docker run -d --name luban4412-mysql \
  -e MYSQL_ROOT_PASSWORD=Luban4412Pass \
  -p 13350:3306 mysql:8.0.46 \
  --wait-timeout=8 --max-connections=100

# 建普通用户（root 有 SUPER 名额，测配额要普通用户）
docker exec -it luban4412-mysql mysql -uroot -pLuban4412Pass -e \
  "CREATE USER 'pooluser'@'%' IDENTIFIED BY 'PoolUser4412'; GRANT ALL ON poollab.* TO 'pooluser'@'%'; FLUSH PRIVILEGES;"

cd code && go mod init pool && go get github.com/go-sql-driver/mysql@v1.9.3
go build -o pool pool.go
./pool setup            # 建库建表灌 1000 行（幂等）
./pool connect-cost 200 # 不池化 vs 池化
./pool sweep            # 池大小 2/5/10/20/40 扫描
./pool exhausted        # 池借空超时
./pool leak             # 连接泄漏
./pool stale bad        # 失效连接（不设寿命）
./pool stale fixed      # 失效连接（设寿命）
# 配额实验：先 SET GLOBAL max_connections=10，再 ./pool quota，之后改回 100
```

原理版：

```bash
cd code && go run principle.go
```

## 浮动说明

- `connect-cost` 的单次耗时随机器负载/network/MySQL 版本浮动，本机比值在 5–15× 之间；稳定结论是“建连成本远大于复用查询”，不是精确的 11.27×。
- `sweep` 的平均/p95 耗时受调度与 `SELECT SLEEP(0.05)` 精度影响会漂；稳定的是拐点位置（容量 ≥ 到达率时超时归零）。
- `stale` 的 `connection_id` 是 MySQL 分配的整数，每次跑都不同；稳定的是“第二次查询换了连接号”。
- 实验结束未删除远程任何容器、用户或数据；`max_connections` 已从 10 调回 100。
