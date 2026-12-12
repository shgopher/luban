# 44.22 计数系统 示例区

对应正文：[44.22 计数系统](../../../v2/L4-组件与技术/44-数据库/44.22-计数系统.md)

两层演示：

- **原理版** `code/principle.go`：离线可跑的计数布局 + 合批最小实现，`go run` 即可，不依赖 MySQL/Redis。
- **生产版** `code/main.go`：真实 MySQL 8.0.46 + Redis 7.4，四个子命令 `mvcc` / `exact` / `batch` / `redis`，覆盖 MVCC 可见性、同事务精确计数、合批写、Redis 内存。

## 真实回显

- `raw/01-mysql-and-go.txt`：MySQL COUNT 成本（EXPLAIN ANALYZE / Handler_read_next / TABLE_ROWS 误差）、Go 三会话可见性、同事务 vs 跨事务、合批 25×、Redis 每 key 内存与两条失败路径。

## 跑法

本机用 Docker（端口 13322 / 16379）：

```bash
docker run -d --name luban4422-mysql -e MYSQL_ROOT_PASSWORD=Lb4422Root \
  -e MYSQL_DATABASE=cntlab -p 13322:3306 mysql:8.0.46 --innodb-buffer-pool-size=256M
docker run -d --name luban4422-redis -p 16379:6379 redis:7.4-alpine

# 灌 20 万行 t_order（递归 CTE）
mysql -h127.0.0.1 -P13322 -uroot -pLb4422Root < sql/setup.sql

cd code
go mod init counterlab && go get github.com/go-sql-driver/mysql@v1.9.3
go build -o counterlab main.go
./counterlab --dsn 'root:Lb4422Root@tcp(127.0.0.1:13322)/cntlab' mvcc
./counterlab --dsn 'root:Lb4422Root@tcp(127.0.0.1:13322)/cntlab' exact
./counterlab batch

# 原理版离线跑
go run principle.go

# Redis 内存实测
redis-cli -p 16379 SET cnt:1 1
redis-cli -p 16379 MEMORY USAGE cnt:1    # 48 字节
```

## 浮动说明

- `COUNT(*)` / `COUNT(uid)` 的 EXPLAIN ANALYZE 毫秒数随机器负载浮动；稳定结论是“`COUNT(*)` 走最小索引树、`COUNT(字段)` 全表扫”，不是精确的 5.29ms / 27.2ms。
- `TABLE_ROWS` 是采样估算：实验里定格在 97943、真实 200000，误差约 51%；`ANALYZE` 后回到 200376。抽样值每次采样会漂，误差量级（40%–50%）稳定。
- `batch` 的本地 CPU 时间会漂，Go 版实测合批比逐条慢（10.53ms vs 1.30ms）；这正说明合批买的是网络往返削减，不是 CPU。
- Redis 每 key 字节数随 key 长度与 value 编码浮动；`cnt:key:12345` 这种短 key 实测约 51 B/key，长 key 更大。
