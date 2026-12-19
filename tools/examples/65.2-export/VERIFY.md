# 65.2 验证记录

**验证环境**：远程 Ubuntu 24.04.1 LTS（Linux x86_64），Docker 29.10.2；容器 `postgres:16-alpine`（PostgreSQL 16.16）、`hashicorp/vault:1.19.0`（dev 模式，Transit 引擎）、`golang:1.27.1-bookworm`（Go 1.27.1 静态二进制）；依赖 `github.com/lib/pq v1.10.9`。验证结束后已删除全部 `luban652-*` 容器、网络、卷、Vault 镜像与 `/root/luban652` 工作目录。

**原始日志**：`logs/remote/`（`principle.txt`、`init.txt`、`status.txt`、`export.txt`、`kms-pause.txt`、`pitr.txt`、`shred.txt`、`governance.txt`）。

## 逐项结果

| 验证项 | 命令 | 真实结果 | 日志 |
|---|---|---|---|
| 原理版 offset vs keyset | `go run ./export` | offset 得到 `[9 10 11 12]`（回填 2 行后重复 9、10）；keyset 得到 `[11 12]` | `principle.txt` |
| 原理版 envelope + shred | `go run ./shred` | shred 后读 t-002 备份副本 `cipher: message authentication failed`；t-001 照常解出 `alice@a.example` | `principle.txt` |
| 原理版 nonce 复用 | `go run ./nonce` | `C1 xor C2 = P1 xor P2 = 00000000000000080909`，GCM 不报错 | `principle.txt` |
| 初始化 | `saasctl init` | t-001 12,347 行、t-002 1,284 行、t-003 4,002 行；Vault 包裹后 89 字节，DEK 指纹 464f6a86 / 08998155 / 3dd5b47a | `init.txt` |
| 按租户导出 | `saasctl export --tenant t-001 --page 5000` | 3 个 part，`8bf30a6c / 9e81c27d / bd27f1b3`，total_rows=12347 | `export.txt` |
| 断点续传 + 幂等 | `--stop-after 2` 后 `--resume` | 中断提示 last_id=10000；续传只写 part3 且哈希 `bd27f1b3` 与全量一致；已完成后再 resume 不重复导出 | `export.txt` |
| KMS 不可用 | `docker pause luban652-vault` 后 `read t-001` | 14,556 ms 后 exit=1（`context deadline exceeded`）；unpause 后读取成功 | `kms-pause.txt` |
| PITR 单租户恢复 | `pg_basebackup` + `recovery_target_time=T1` | 临时实例 10,013 ms 可读写；`temp_t-002=1284`、`temp_t-001=12352`、T1 之后的行=0；生产库 `prod_t-002=1284`、`prod_t-001=12354`、T1 之后的行=2；抽取+导回 2,864 ms；导回后读取成功 | `pitr.txt` |
| 删除 dry-run | `shred-plan --tenant t-002` | 列出 5 个资产和行数（主库/索引/数仓/备份各 1284，audit 4 条），不改数据 | `shred.txt` |
| 冷却期可取消 | `shred-request --grace 60s` → `read` 拒绝 → `shred-cancel` | 申请后读 t-002 被拒（pending_shred）；取消后恢复 active 且读取成功 | `shred.txt` |
| L1-L3 删除与回执 | `delete-execute` | records 1284（xid=807）、records_index 1284、warehouse_dim_user 1284；备份仍 1284 行且可解出 `user-00001@t-002.example` | `shred.txt` |
| 二次取消/提前 finalize | `shred-cancel` / `shred-finalize` | 删除后取消被拒（deleted_pending_key）；冷静期剩 51 秒时 finalize 被拒 | `shred.txt` |
| 销毁密钥 | 冷静期到点后 `shred-finalize --approved-by ops-b` | Vault DELETE 返回 204；`wrapped_dek=NULL`；备份 52 字节密文仍在但解不开；Vault 只剩 t-001/t-003 密钥；t-001 正常读取 | `shred.txt` |
| 数据驻留 | `route --tenant t-001 / t-002 / t-404` | t-001→cn-north-1、t-002→eu-central-1；t-404 无映射 fail-closed 拒绝 | `governance.txt` |
| 跨租户与审计 | `cross-read` 无工单 / 带工单；`audit --tenant t-002` | 无工单拒绝并记 denied；带 `T-2026-0099` 放行；t-002 审计链含申请、取消、删除、备份检查（ok/denied）、销毁 | `governance.txt` |

## 已知边界

- Vault 用 `-dev` 模式（内存存储），仅用于演示密钥生命周期；生产需用持久化存储、自动解封与备份。
- 演示在共享 1 核主机上运行，PITR 耗时（10.0 s）主要是容器启动，不代表生产 RTO；正文的 RTO 表按公式估算并标注。
- 备份副本 `records_backup` 是同一 PostgreSQL 实例里的表，用来模拟“保留 35 天的备份/旧副本”；真实备份仓需单独验证。
- `prod/run.sh` 的 `all` 未在远程整段重跑（远程执行的是它的分步等价命令并逐段留日志），`bash -n` 语法检查通过。
