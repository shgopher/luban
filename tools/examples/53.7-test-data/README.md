# 53.7 示例区：测试数据管理——独立、确定、可清理

对应节：[53.7 测试数据管理](../../../../v2/L5-工程效能/53-测试与质量保障/53.7-测试数据管理.md)

## 这套示例证明什么

两段真 Go 程序，回答「怎么让每个测试都拿到自己那份、跑完不留下」：

1. **原理版**（`principle/`）：约 150 行标准库程序。一个 factory 把「唯一 ID + 固定时钟 + 字段默认值」收在一处；20 个并发任务各造各的数据、按 LIFO 清理，输出 `冲突=0 / 保存 20 / 清理后 0`；再连造 100 个 ID 证明唯一、注入固定时钟证明确定；最后用硬编码 `id=1` 演示第二次就撞 `duplicate id "1"`。不用 Docker，`go run .` 即跑。
2. **生产版**（`production/`）：真 `postgres:16-alpine` 容器 + `pgx/v5 v5.7.1`。四条路径：run-id 唯一前缀连跑两轮都 0 残留；硬编码 `id=1` 第二轮撞主键 `SQLSTATE 23505`；故意不清理被父测试抓到残留 2 条；按前缀批量删除 2 条、别人前缀 `keep-0001` 保留。

完整真实回显在 [`raw/remote.txt`](raw/remote.txt)。

## 跑法

前置：Go 1.24+、Docker（生产版需要）。

### 原理版（不需要 Docker）

```bash
cd tools/examples/53.7-test-data/principle
go run .
```

### 生产版（远程 Ubuntu 24.04.1 / Docker 29.10.2 实测）

```bash
cd tools/examples/53.7-test-data/production
bash run_all.sh
# 或手动：
docker run -d --rm --name td537-pg \
  -e POSTGRES_PASSWORD=test -e POSTGRES_DB=app -p 15437:5432 postgres:16-alpine
# 就绪必须走 TCP：docker exec td537-pg pg_isready -U postgres -d app -h 127.0.0.1
DSN='postgres://postgres:test@127.0.0.1:15437/app?sslmode=disable' ./td537 run-id
DSN='...' ./td537 collide
DSN='...' ./td537 leftover
DSN='...' ./td537 dropall
# 可退：只停本次容器，--rm 自动删
docker stop td537-pg
```

一键脚本（远程路径版）见 [`production/run_all.sh`](production/run_all.sh)。

## 真实输出索引（raw/）

| 文件 | 内容 |
|---|---|
| `remote.txt` | 远程 Ubuntu 24.04.1 / Go 1.24.5 / Docker 29.10.2：原理版 + 生产版四路径，一次跑完的完整回显 |

## 版本与环境

- 远程服务器：Ubuntu 24.04.1，内核 6.8.0-48-generic，Go 1.24.5 linux/amd64，Docker 29.10.2。
- 生产版依赖：`github.com/jackc/pgx/v5 v5.7.1`（`go.mod` 钉死），镜像 `postgres:16-alpine`（digest `sha256:32d89e53…`）。
- 就绪检测两个坑都已在脚本里处理：① `pg_isready` 默认走 unix socket，会命中 postgres 初始化时的临时服务提前返回 ready，必须加 `-h 127.0.0.1` 走 TCP；② 客户端连接加指数退避重试，容忍数据库启动的几秒。
- 验证只创建 `/root/luban537-20261216/` 一个目录和 `td537-pg` 容器；容器 `--rm`，结束只停这一个，未删除远程既有容器、镜像、目录或数据。
