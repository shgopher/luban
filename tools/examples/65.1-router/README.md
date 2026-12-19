# 65.1-router：租户路由与连接预算

[65.1 租户隔离模型](../../../v2/L4-组件与技术/65-多租户SaaS/65.1-租户隔离模型.md) 的配套代码与实测原始输出。所有实测在远程 Ubuntu 24.04.1（Docker 29.10.2，`postgres:16-alpine` 内 PostgreSQL 16.16，`golang:1.27.1-bookworm`）上完成。

| 路径 | 内容 | 跑法 / 对应正文 |
|---|---|---|
| `router/main.go` | 纯标准库租户路由器：缓存、版本失效、`fail closed` | `go run ./router`，对应原理版 |
| `conns/main.go` | Go 客户端连接与 fd 上限探测（Linux 用 `getrusage` 取峰值 RSS） | 需 Linux 且 `ulimit -n 10240`：`go run ./conns`，对应计数器一 |
| `verify/pg-conn-probe.sh` | PostgreSQL 连接槽位与 `RssAnon` 探针 | 用文章生产版 `docker exec -i -e PGPASSWORD=pg luban651-pg sh -s < verify/pg-conn-probe.sh` |
| `verify/pg-catalog.sh` | 1 个 vs 3000 个 schema 的 catalog 对照、单事务 3000 schema 失败路径、`pg_dump` 耗时 | `docker exec -i -e PGPASSWORD=pg luban651-pg sh -s < verify/pg-catalog.sh` |
| `verify/pg-shared.sh` | 200 万行共享表倾斜、点查 / 聚合、漏 `tenant_id` 的 UPDATE 与 ROLLBACK | `docker exec -i -e PGPASSWORD=pg luban651-pg sh -s < verify/pg-shared.sh` |

## 原始输出

| 文件 | 内容 |
|---|---|
| `raw/01-env.txt` | 测试机与 Docker / 镜像环境 |
| `raw/01b-image-digest.txt` | 镜像 digest |
| `raw/02-pg-conn-probe.txt` | 90 条常驻连接后普通角色只剩 7 个槽位、`RssAnon` 实测 |
| `raw/03-go-router.txt` | `router` 原理版运行输出（命中 / 未命中 / 9046 倍 / 命中率 0.9990） |
| `raw/04-go-conns.txt` | Go 客户端 5118 条连接、第 5119 条 `too many open files` |
| `raw/05-pg-catalog.txt` | 3000 schema 的 catalog 行数、查询中位耗时与第 756 个 schema 的 `out of shared memory` |
| `raw/06-pg-dump.txt` | 单 schema 与全库 `pg_dump --schema-only` 耗时 |
| `raw/07-pg-shared.txt` | 200 万行共享表点查、聚合、UPDATE 2 与 ROLLBACK |
| `raw/07b-pg-shared-plan-after-analyze.txt` | `ANALYZE` 后的执行计划 |
| `raw/08-pg-cleanup.txt` | 清理实验库与 `app` 角色的回显 |

## 说明

- 根目录下的 `baseline.*`、`catalog*.sql`、`catalog2.out`、`conn-probe*`、`conns.out`、`pg-init.sh`、`router.out`、`shared.*` 是早期手工基线文件；正文当前引用的可复现脚本与数字以 `verify/` 和 `raw/` 为准。
- 实验结束后已删除容器 `luban651-pg`、远程工作目录 `/root/luban651-20261218` 以及库内实验库和角色（见 `raw/08-pg-cleanup.txt`）。
