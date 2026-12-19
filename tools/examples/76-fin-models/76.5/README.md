# 76.5 合规审计与多活：配套示例

[76.5 合规审计与多活](../../../../v2/L4-组件与技术/76-金融核心架构/76.5-合规审计与多活.md) 的配套代码与实验脚本。

## 两套代码，同一组输入

- `main.go`：**原理版**，只用 Go 标准库。5 条审计记录串哈希链 + 篡改第 3 条后断链 + RTO/RPO 估算。初始 `prev_hash` 是 64 个 0，公式与生产版一致，所以屏幕上打印的前 16 位哈希与生产版 C1 逐条对得上。
- `pg/`：**生产版**，在 Linux 的 Docker 里跑一主一备两台 **PostgreSQL 16.16（postgres:16-alpine）**：
  - 只追加审计表（`02_audit.sql`）：触发器自动接链、触发器拒绝 UPDATE/DELETE/TRUNCATE、`app_role` 只有 SELECT/INSERT；
  - 同步/异步流复制与提升（`setup.sh`、`demo_a_sync.sh`、`demo_b_failover.sh`）；
  - 篡改三阶段与外部锚点（`demo_c_audit.sh`）；
  - 账务三项校验（`check_ledger.sql`）。

## 跑法

原理版（在 `tools/examples/76-fin-models/` 下）：

```bash
go run ./76.5
```

生产版（Linux / Ubuntu，Docker 可用，能拉 `postgres:16-alpine`；脚本只创建 `luban765-*` 资源）：

```bash
cd tools/examples/76-fin-models/76.5/pg
bash run_all.sh          # 清理残留 → 建主备 → 同步阻塞 → 异步切换 → 审计篡改 → 三项校验
bash teardown.sh         # 删除 luban765 前缀容器、网络、卷
```

单步运行：`bash setup.sh` → `bash demo_a_sync.sh` → `bash demo_b_failover.sh` → `bash demo_c_audit.sh`。

## 原始输出

`pg/raw/` 下的输出来自 2026-12-18 的远程 Ubuntu 24.04.1 实验机（1 核 / 1968 MB，Docker 29.10.2，共享主机负载 5–30），可逐字对照：

- `env.txt`：环境信息；
- `setup.txt`：PG 16.16、主备流复制建立；
- `a-sync-block.txt`：同步模式下备库失联，写入卡在 `SyncRep`；
- `b-failover.txt`：异步丢失 200 笔、提升段 3.35 秒、fencing、重建备库、补录后三项校验通过；
- `c-audit.txt`：权限拦截、触发器拦截、三阶段篡改与锚点检出；
- `teardown.txt`：清理结果。

原理版输出在 `../raw-76.5.txt`。共享实验机的耗时（如提升段秒数）会随负载浮动，哈希、行数、校验结论不会。
注：`pg/raw/b-failover.txt` 里「从旧主导出差额行数: 400 (含表头=1)」中的「含表头=1」是当时脚本标注口误；`missing-legs.csv` 实际 400 行全部是数据（200 笔 × 一借一贷 2 行），不含表头，`COPY 400` 即数据行数。脚本里的标注已更正。
