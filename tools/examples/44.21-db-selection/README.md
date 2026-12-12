# 44.21 数据库选型方法：硬约束、加权打分、PoC、ADR

对应正文：[44.21 数据库选型方法](../../../v2/L4-组件与技术/44-数据库/44.21-数据库选型方法.md)。

## 环境与复现前置

- 本机 macOS 24.6.0 / Docker 29.9.2 / Go 1.27.1 / `sqlite3` 3.43.2。
- MySQL 容器 `luban4421-mysql`：`mysql:8.0.46`，端口 13306，缓冲池 128MB，库 `luban4421`。
- PostgreSQL 容器 `luban4421-pg`：`postgres:16.9`，端口 15432，库 `luban4421`。
- Go 驱动 `go-sql-driver/mysql v1.11.0` 与 `pgx/v5 v5.13.0` 已在模块缓存中，用 `GOPROXY=off` 离线编译。
- 本地实验容器可停可删；**远程服务器上的任何对象都没有清理**（本次远程登录凭据被拒绝，未创建远程对象）。

```bash
# 1 启动两侧数据库
docker run -d --name luban4421-mysql -e MYSQL_ROOT_PASSWORD=root123 \
  -e MYSQL_DATABASE=poc -p 13306:3306 mysql:8.0.46 --innodb-buffer-pool-size=128M
docker run -d --name luban4421-pg -e POSTGRES_PASSWORD=root123 \
  -e POSTGRES_DB=luban4421 -p 15432:5432 postgres:16.9

# 2 建表灌数：各 10 万用户 + 20 万订单
docker exec -i luban4421-mysql mysql -uroot -proot123 < code/01-mysql-setup.sql
docker exec -i luban4421-pg psql -U postgres -d luban4421 < code/02-pg-setup.sql

# 3 原理版：纯 Go 打分模型
cd code && go run score.go | tee ../raw/00-score-model.txt

# 4 生产版：同负载实测
cd poc && GOFLAGS=-mod=mod GOPROXY=off go build -o poc . && ./poc | tee ../../raw/03-poc-benchmark.txt

# 5 失败路径与 SQLite 边界
bash code/03-failures.sh | tee raw/04-failures.txt
bash code/04-sqlite-lock.sh | tee raw/05-sqlite-lock.txt
```

## 两层演示与原始回显

| 文件 | 对应正文 | 内容 |
|---|---|---|
| `code/score.go`、`raw/00-score-model.txt` | 原理版 | 硬约束淘汰 + 加权打分；订单场景 TiDB 4.20 / MySQL 4.10，检索场景只加权时 MySQL 4.05 压过 ES 3.75，改成硬约束后只剩 ES |
| `raw/01-mysql-setup.txt`、`raw/02-pg-setup.txt` | 生产版·数据面 | 两侧各 10 万用户、20 万订单，索引一致 |
| `code/poc/main.go`、`raw/03-poc-benchmark.txt` | 生产版·实测 | 四个场景的均值与 p95；本机 Docker 下 PostgreSQL 四类都更快，不能外推 |
| `raw/04-failures.txt` | 生产版·失败路径 | MySQL 1055 / 1146，PostgreSQL 22P02、未加引号表名折叠成小写 |
| `raw/05-sqlite-lock.txt` | 嵌入边界 | 回滚日志与 WAL 下第二个写者都报 `database is locked (5)`；WAL 下读者读到提交前的 2 行 |
| `code/ADR-001.md` | 决策记录 | 为什么选 MySQL、PoC 证据、后果、触发条件与退出路径 |

## 口径与漂移

- **分值来源**：六个维度的 1–5 分是示例用的经验刻度，不是基准测试；真实项目要用自己的 PoC 数替换。手算示例：MySQL `5×0.30+2×0.10+4×0.30+3×0.10+4×0.10+5×0.10 = 4.10`。
- **实测边界**：PoC 是本机 Docker、20 万行、热缓存下的结果；延迟数值会随机器负载漂移，正文只把它当「两个都可行」的证据，不外推生产结论。
- **TiDB 未跑**：需要 TiKV 与 PD 组成接近生产的形态，本机资源不足，正文明确标「未验证 + 缺什么条件」，没有把原理版 4.20 分冒充实测。
- **方言速查边界**：SQLite 的 `RIGHT JOIN`、`ALTER VIEW`、大小写等条目未在本次逐条复测；本次只复测了 MySQL Linux 表名大小写（1146）。
- **可退**：实验容器用 `docker stop luban4421-mysql luban4421-pg` 即可停掉；生产侧退路写在 `code/ADR-001.md`——先只读副本分流，再评估分库分表，数据退出靠每日可导入的逻辑备份。
