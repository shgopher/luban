# 75.5 生产版：PostgreSQL 16 退货处置与赔付台账

对应正文：[75.5 逆向与异常](../../../../../v2/L4-组件与技术/75-供应链与物流架构/75.5-逆向与异常.md)

## 文件

| 文件 | 作用 |
|---|---|
| `verify.sh` | 启动一次性 PostgreSQL 16 容器（`postgres@sha256:74da1b01…`，16.16），按顺序执行全部 SQL 并把原始回显写入 `raw/`，结束时自动 `docker rm -f` |
| `sql/schema.sql` | 六张表：`return_order`、`disposition_rule`、`inspection`、`ledger`（`idem_key UNIQUE`、金额与冲正 CHECK）、`claim_rule`（联合主键版本）、`claim_ticket`（冻结金额、`paid/reversed`） |
| `sql/seed.sql` | 3 张退货单、处置规则、1 张 v1 丢件赔付工单 |
| `sql/disposition.sql` | 第一步：按原因查去向、质检写库、登记回收 |
| `sql/idempotency.sql` | 失败路径一：无唯一约束重复退款 20,000 分 vs 幂等键 `ON CONFLICT DO NOTHING` 只退 10,000 分 |
| `sql/regrade.sql` | 失败路径二：质检改判只改结论造成账实不符 vs 事务内冲正 −5,700 + 新回收 3,000；正数冲正被 CHECK 拦截并 ROLLBACK |
| `sql/rule_version.sql` | 失败路径三：直接改 v1 规则导致历史工单对不上 vs 追加 v2 规则；工单 2 申诉改为 `reversed` |
| `sql/reconcile.sql` | 对账：4 张退货单的质检回收 = 台账净回收 |

## 跑法

在装好 Docker 的 Linux/macOS 机器上执行：

```bash
bash verify.sh
```

脚本自动创建并清理容器（如 `luban755pg-<pid>`），结束时退出码 0。也可以用固定摘要手动执行：

```bash
docker run --rm -v "$PWD/sql":/sql:ro -w /sql \
  postgres@sha256:74da1b01945a2d0fa0970e7fdcb172e5b8efc45f87d0ead19be6f95f0c0e663d \
  sh -c 'postgres --version'
```

## 真实回显

`raw/00-version.txt` ~ `raw/05-reconcile.txt` 为 2026-12-18 在远程 Ubuntu Docker（PostgreSQL 16.16 on x86_64-pc-linux-musl）上跑出的原始输出，本机 Docker（PostgreSQL 16.16 on aarch64）结果一致。关键行：

- 第一步 3 张退货单去向：SO-1001（无理由 → 区域退货仓，成本 800 分 / 回收 5,700 分 / 2 天）、SO-1002（质量问题 → 供应商直退，400 / 5,000 / 7）、SO-1003（运输破损 → 就地报废，200 / 3,000 / 1）。
- 失败路径一：naive 表 `rows=2 refund_cents=20000`；正确台账 `rows=1 refund_cents=10000`（第二次 `INSERT 0 0`）。
- 失败路径二：只改质检表 → `SCRAP | inspection_recovery 3000 | ledger_recovery 5700`；正确事务 → `3000 | 3000 | reversals 1`；错误正数冲正触发 `violates check constraint "ledger_check"`，`ROLLBACK` 后质检员仍为「质检员-王」，`bad_rows=0`。
- 失败路径三：直接改 v1 → `id 1 paid_cents 30000 rule_cents 40000`（随后 ROLLBACK）；追加 v2 后工单 1（v1）30,000/30,000、工单 2（v2）40,000/40,000；工单 2 改 `reversed` 后 `paid_tickets=1 paid_cents=30000 reversed_tickets=1`。
- 对账：4 张退货单 `inspection_recovery = ledger_recovery`（5700/5000/3000/3000）。
