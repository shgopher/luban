# 74.4 生产版：PostgreSQL 16 归因重算与扣量账本

对应文章：[74.4 归因与反作弊](../../../../../v2/L4-组件与技术/74-广告与营销架构/74.4-归因与反作弊.md)

## 跑法

前置：Linux + Docker，本地已有 `postgres:16-alpine` 镜像（服务端版本 16.16）。

```bash
cd tools/examples/74-ad-models/74.4/production
bash verify.sh
```

脚本会：

1. 启动一次性容器 `luban744pg`（`--rm`，结束时 `docker rm -f`）；
2. 执行 `sql/schema.sql`、`sql/seed.sql`；
3. 依次跑窗口计数、首次归因、迟到点击（错误写法 → 正确重算）、作弊识别、扣量两次、负数金额回滚、申诉退回；
4. 把每一步的真实输出写到 `raw/`。

## 文件

- `sql/schema.sql`：5 张表（conversion / touchpoint / attribution_line / click_charge / deduction）。
- `sql/seed.sql`：3 次转化、6 个触点（另含迟到的 `t7` 在 `late_click.sql`）、5 条正常点击、60 条 `d999` 作弊点击。
- `sql/window.sql`：168h vs 720h 窗口计数。
- `sql/attribute_last_click.sql`：事务内先删后写 last-click 归因。
- `sql/late_click.sql` / `sql/upsert_bug.sql`：迟到点击与“只 UPSERT 不删旧行”的失败复现。
- `sql/fraud_detect.sql`：作弊设备识别。
- `sql/deduct.sql`：幂等扣量（重复执行结果一致）。
- `sql/rollback.sql`：负数金额触发 CHECK 后整笔事务 ROLLBACK。
- `sql/reversal.sql`：渠道申诉后撤销一笔扣量。
- `raw/`：远程 Ubuntu Docker 真实执行回显（2026-12-18）。

## 真实输出摘要

| 步骤 | 真实结果 |
|---|---|
| PostgreSQL 版本 | `PostgreSQL 16.16 on x86_64-pc-linux-musl` |
| 窗口计数 | conv1 3/3、conv2 2/2、conv3 0/1 |
| 首次 last-click 归因 | conv1 私域 20000、conv2 信息流 30000 |
| 迟到点击 + 只 UPSERT | conv2 value_cents=30000，ledger_rows=2，credited_cents=60000（多记一倍） |
| 正确重算（先删后写） | conv1 私域 20000、conv2 私域 30000 |
| 作弊识别 | d999：60 次点击、60 次 3 秒内安装、billed_cents=3600 |
| 扣量第一次 / 第二次 | `INSERT 0 60` → 60 行/3600 分；再跑 `INSERT 0 0` → 仍 60 行/3600 分 |
| 事务回滚 | CHECK 约束报错 → ROLLBACK；c001 仍为 billed、扣量 0 行 |
| 申诉退回 | active 59 行/3540 分，reversed 1 行 |