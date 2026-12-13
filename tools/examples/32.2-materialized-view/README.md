# 32.2 物化视图 · 可复现实验

对应正文：[32.2 物化视图](../../v2/L2-架构风格/32-数据模式/32.2-物化视图.md)。

两层演示都在这里：

- **原理版** `main.go`：Go 标准库，内存 map 当「预计算结果」，扫切片当「原始查询」。
- **生产版** `run-remote.sh`：远程 Ubuntu + Docker `postgres:16.4` 容器 `luban322-pg`，库 `lab322`，20 万订单；建真物化视图、并发刷新、量陈旧窗口、复现三条失败路径。

## 跑法

### 原理版（本机，macOS / Go 1.22+）

```bash
cd tools/examples/32.2-materialized-view
go vet ./...
go run . | tee raw/principle-go.txt
```

### 生产版（远程 Linux，需 Docker 与 ssh 公钥登录）

```bash
# 一次性准备：镜像与容器只创建，不删
ssh -o BatchMode=yes root@<host> 'docker pull postgres:16.4'
ssh -o BatchMode=yes root@<host> 'docker run -d --name luban322-pg \
  -e POSTGRES_PASSWORD=luban322pass -e POSTGRES_DB=lab322 \
  -p 55432:5432 postgres:16.4'

# 跑实验（脚本在远程执行；只 CREATE / INSERT / UPDATE，不 DROP / DELETE / TRUNCATE）
ssh -o BatchMode=yes root@<host> 'bash -s' < run-remote.sh | tee raw/remote-2026-12-13.txt
```

脚本里的容器名、库名、端口都写死；重跑前确认 55432 未被占用，且容器名未被别的实验使用。密码只用于初始化容器，不写进仓库。

## 真实回显

- `raw/principle-go.txt`：小样本手算对照、新增订单后的陈旧读数、20 万条构建耗时与 1000 次查询对照。
- `raw/remote-2026-12-13.txt`：PostgreSQL 16.4 版本、20 万订单基线 `EXPLAIN ANALYZE`（Execution Time 143.340 ms，外部排序 3360kB）、MV 点查 0.011 ms、并发刷新 103.125 ms、陈旧 1000 行 / 2.026 秒、刷新后对账一致、三条失败路径与增量刷新对拍。

## 数字为什么会漂

耗时随机器负载、缓冲区冷热、网络往返变化；`\timing` 的客户端时间含往返，比 `EXPLAIN ANALYZE` 的 Execution Time 大。正文对比用同一口径（都用 Execution Time，或都用 `\timing`），不交叉混用。金额、行数、校验和由固定种子 / 固定生成式决定，可逐字对上。

## 回滚说明

本轮实验**只创建、写入**：容器 `luban322-pg`、库 `lab322`、表 `orders` / `refresh_state` / `inc_state` / `daily_sales_inc`、物化视图 `daily_sales_mv` / `daily_sales_noidx_mv`、索引 `daily_sales_mv_dt_key` / `orders_day_idx` / `orders_day_idx2`。未删除远程任何容器、镜像、文件、目录或数据。需要回收时，请先列清单并确认，再按 `docker stop luban322-pg` 等命令处理。
