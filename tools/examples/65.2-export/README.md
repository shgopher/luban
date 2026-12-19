# 65.2 数据隔离与合规 · 示例区

对应正文 `v2/L4-组件与技术/65-多租户SaaS/65.2-数据隔离与合规.md`。
全部示例已在远程 Ubuntu 24.04.1 LTS + Docker 29.10.2 上实跑，原始输出见 [`logs/remote/`](logs/remote/)。

## 目录

| 目录 | 是什么 | 怎么跑 |
|---|---|---|
| `principle/` | 两层演示的**原理版**：纯标准库、每个 27–52 行，不连数据库、不连 KMS | `go run ./export`、`go run ./shred`、`go run ./nonce` |
| `prod/` | 两层演示的**生产版**：PostgreSQL 16.16 + Vault 1.19.0 Transit + Go 1.27.1 静态二进制，14 个子命令 | 见下方“生产版” |
| `logs/remote/` | 远程实跑的原始日志（构建、初始化、导出、KMS 暂停、PITR、删除/销毁、驻留/审计） | 直接看 |
| `legacy/` | 旧版 macOS 演示（已被 `principle/` 与 `prod/` 取代，正文不再引用） | 仅留档 |

## 原理版（本机或任意有 Go 的环境）

```bash
cd principle
go run ./export   # offset 漂移 vs keyset 分页
go run ./shred    # envelope encryption + crypto-shredding
go run ./nonce    # 同一 DEK 复用 nonce，GCM 不报错但泄露 P1 xor P2
```

真实输出（`logs/remote/principle.txt`）：

```
offset 跳过前 10 行取 5 行：[9 10 11 12]
keyset id>10 且 id<=12：    [11 12]
shred 后读 t-002（含备份副本）：cipher: message authentication failed
t-001 DEK 指纹=c9f8fc19 照常解密：alice@a.example err=<nil>（t-002 包裹记录已删=true）
C1 xor C2 = 00000000000000080909
P1 xor P2 = 00000000000000080909
两者相等 = true（GCM 不报错）
```

## 生产版

远程 Ubuntu 上准备 `BASE=/root/luban652`，把 `prod/` 放到 `$BASE/prod/`：

```bash
cd /root/luban652/prod
bash run.sh build     # 在 golang:1.27.1-bookworm 里编译静态二进制 saasctl
bash run.sh up        # 起 postgres:16-alpine（archive_mode=on）与 hashicorp/vault:1.19.0（dev）
bash run.sh init      # 建 10 张表，3 个租户 17,633 行，派生副本，Vault Transit 密钥
bash run.sh export    # t-001 全量导出 3 个 part + 中断续传 + 重投幂等
bash run.sh kms       # 暂停 Vault，读取 502 级失败，unpause 后恢复
bash run.sh pitr      # 整库回退到临时实例 T1，只把 t-002 导回生产库
bash run.sh shred     # dry-run → 申请 → 取消 → 申请 → 删 L1-L3 → 冷静期 → 销毁密钥
bash run.sh gov       # 数据驻留 fail-closed、跨租户工单、按租户审计
bash run.sh down      # 清掉本示例的容器/网络/卷
```

`run.sh` 按本次远程验证的实际命令整理，只操作 `luban652-*` 命名的资源。
验证环境：Ubuntu 24.04.1 LTS、Docker 29.10.2、PostgreSQL 16.16（`postgres:16-alpine`）、
Vault 1.19.0（`hashicorp/vault:1.19.0`）、Go 1.27.1（`golang:1.27.1-bookworm`）、
`github.com/lib/pq v1.10.9`。

## 关键实测数字（详见 `logs/remote/`）

- 导出 t-001（12,347 行，每页 5,000）：`part1=5000 sha256=8bf30a6c`、`part2=5000 9e81c27d`、`part3=2347 bd27f1b3`；中途退出后续传的 `part3` 哈希与全量一致，`total_rows=12347`。
- PITR：临时实例恢复到 T1 用 10,013 ms；只抽 t-002（1,284 行）并导回用 2,864 ms；导回后生产库 `t-002=1284`、`t-001=12354`（T1 之后的 2 行保留），而临时实例 `t-001=12352`（缺 T1 之后的 2 行）。
- 删除：L1 `records` 删 1,284 行（`xid=807`），L2 `records_index`、L3 `warehouse_dim_user` 各 1,284 行；备份副本 `records_backup` 仍 1,284 行且销毁前可解出 `user-00001@t-002.example`。
- 销毁：Vault `DELETE /v1/transit/keys/tenant-dek-t-002` 返回 204；之后备份密文仍在（52 字节）但 `wrapped_dek IS NULL` 解不开；Vault 只剩 `tenant-dek-t-001`、`tenant-dek-t-003`。
- KMS 暂停：`read t-001` 在 14,556 ms 后失败（HTTP 客户端超时 8 s + 容器启动），unpause 后立即恢复。
