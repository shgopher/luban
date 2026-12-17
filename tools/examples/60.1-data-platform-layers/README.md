# 60.1 数据平台分层 · 示例区

- `principle/main.go`：原理版 Go 门禁，零第三方依赖，在 `principle/` 下 `go run main.go` 即可。
- `production/`：生产版 PostgreSQL 16 + Go 门禁。
  - `schema.sql` / `seed.sql`：三张表（datasets / pipelines / pipeline_inputs）与 7 数据集、6 任务样例。
  - `main.go` + `go.mod` + `go.sum`：读 PostgreSQL 的 R1–R4 门禁（pgx v5.13.0），支持 `--warn-only`，数据库不可达时 exit 2。
  - `run.sh`：起 PostgreSQL 16 容器、导入 SQL、编译静态二进制 `gate`。
  - `gate.sh`:在 Docker 网络内运行门禁；`cleanup.sh`：清理容器/网络/本地二进制。
- `raw/`：2026-12-17 在远程 Ubuntu 24.04.1 LTS（内核 6.8）Docker 上的原始回显：
  - `principle.txt`：`golang:1.27.1-bookworm` 中 `go run main.go`。
  - `production-run.txt`：`postgres:16-alpine` + 门禁基线（6 错 / 1 告警 / 74 分 / exit 1）。
  - `production-failure1.txt`：新增越层任务 `sales_fast` 被 R2 拦下（7 错 / exit 1）及删除回滚。
  - `production-failure2.txt`：停库后门禁失败关闭（exit 2），起库后恢复。
  - `production-failure3.txt`：例外工单过期、改未来、清空三种状态。
  - `production-warn-only.txt`：`--warn-only` 灰度（exit 0）。
  - `production-rollback.txt`：`pg_dump` 备份恢复到 `platform_restore` 后重跑门禁。
  - `production-cleanup.txt`：远程容器 / 网络 / 目录清理核对。