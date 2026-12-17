# 53.3 示例区：集成测试——mock 假设 vs 真实契约

对应节：[53.3 集成测试：真实依赖、契约缺口、数据隔离](../../../../v2/L5-工程效能/53-测试与质量保障/53.3-集成测试.md)

## 这套示例证明什么

不用 Python 模拟，直接跑两段真 Go 程序：

1. **原理版**（`principle/`）：20–40 行标准库程序。一个客户端按自己假设的字段名 `user_name` 解析响应；单元测试里 mock 返回 `张三` 绿，真实 HTTP 服务返回 `name` 字段，客户端读到空串——**同一段代码、同一个人，mock 绿、真实契约红**。
2. **生产版**（`production/`）：真 `postgres:16-alpine` 容器 + `pgx/v5` 驱动。跑通「建表 → `$1` 占位符插入 → 读回 `张三`」，再故意犯两个错：SQLite 方言 `INSERT OR REPLACE`、`?` 占位符，真实 Postgres 都用 `SQLSTATE 42601` 拒绝；最后给 DB 未启动的 `connection refused` 路径与可退命令。

完整真实回显在 [`raw/remote-docker.txt`](raw/remote-docker.txt)。

## 跑法

前置：Go 1.24+、Docker（生产版需要）。

### 原理版（不需要 Docker）

```bash
cd tools/examples/53.3-integration-test/principle
go run .
# mock: UserName()="张三"
# real: HTTP 200, user_name="" (want 张三)
```

### 生产版（远程 Ubuntu 24.04 / Docker 29.10.2 实测）

```bash
cd tools/examples/53.3-integration-test/production
docker run -d --name luban533-pg-verify \
  -e POSTGRES_PASSWORD=test -e POSTGRES_DB=app \
  -p 15433:5432 postgres:16-alpine
# 等服务就绪
until docker exec luban533-pg-verify pg_isready -U postgres -d app >/dev/null 2>&1; do sleep 1; done
DSN='postgres://postgres:test@127.0.0.1:15433/app?sslmode=disable' go run .
# 失败路径：把端口换成 15434（未启动）
DSN='postgres://postgres:test@127.0.0.1:15434/app?sslmode=disable&connect_timeout=3' go run .
# 可退：只删本次建的容器
docker rm -f luban533-pg-verify
```

一键脚本（远程路径版）见 [`production/run_all.sh`](production/run_all.sh)。

## 真实输出索引（raw/）

| 文件 | 内容 |
|---|---|
| `remote-docker.txt` | 远程 Ubuntu 24.04.1 / Go 1.24.5 / Docker 29.10.2：原理版 + 生产版成功路径 + 两条 SQL 方言/占位符失败 + 连接失败 + 可退，一次跑完的完整回显 |

## 版本与环境

- 远程服务器：Ubuntu 24.04.1，内核 6.8.0-48-generic，Go 1.24.5 linux/amd64，Docker 29.10.2。
- 生产版依赖：`github.com/jackc/pgx/v5 v5.7.1`（`go.mod` 钉死），镜像 `postgres:16-alpine`。
- 验证只创建 `/root/luban533-integration-20261216/`、`/root/luban533-pg-20261216/` 两个目录和 `luban533-pg-verify` 容器；结束时只删除该容器，未删除远程既有容器、镜像、目录或数据。测试期间为排查 testcontainers 卡死，曾删除两个本次自己创建的孤儿容器（`fervent_bardeen`、`vigilant_pare`），未触碰既有内容。
