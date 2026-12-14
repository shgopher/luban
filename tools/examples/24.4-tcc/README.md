# 24.4 TCC：可复跑的原理版与生产版

对应正文：[24.4 TCC：空回滚、幂等、悬挂](../../../v2/L1-分布式原理/24-分布式事务/24.4-TCC.md)

## 原理版：map 版状态机，先看懂三种异常

环境：本机 macOS arm64 / Go 1.27.1，`go.mod` 钉 `go 1.24`，无第三方依赖。

```bash
cd tools/examples/24.4-tcc
go run . > raw/local-go.txt
go vet ./...
```

真实回显见 [`raw/local-go.txt`](raw/local-go.txt)。完整源码在 [`main.go`](main.go)。

这里**故意**用两个 Go `map` 表示「业务表」和「分支表」。原理版要回答的是「状态怎么变」，把数据库客户端、行锁、SQL 方言拿掉，读者才能一眼看出 `Cancel 写栅栏 → Try 读栅栏` 这条主线。真实 SQL、真实报错、可退路径全部由下面的生产版承担，不靠 map 冒充上线证据。

| 场景 | 输入 | 最终 alice 可用 / 冻结 | 看什么 |
|---|---|---|---|
| ① 正常 | Try 100 → Confirm | 900 / 0 | 冻结先发生，Confirm 才扣掉冻结 |
| ② 空回滚 | 只有 Cancel 100 | 900 / 0 | 查无记录也写 `CANCELLED`，不凭空加钱 |
| ③ 悬挂 | Cancel 100 → 迟到 Try 100 | 900 / 0 | 迟到的 Try 读到栅栏，空执行 |
| ④ 幂等 | Confirm ×2；Cancel ×2 | 700 / 0 | 重复确认不多扣，重复取消不多退 |
| ⑤ 空提交 | 只有 Confirm | 700 / 0 | 报错并要求人工介入 |

手算表：初始 1000/0。`tx1` 冻结 100 变 900/100，Confirm 后 900/0；`tx2`、`tx3` 都因为栅栏没有动余额；`tx4` Confirm 200 → 700/0；`tx5` Try 300 后 Cancel → 仍是 700/0。所以程序最后打印 700/0，与手算一致。

## 生产版：远程 MySQL 8.0.46 的真实 SQL

环境：远程 Ubuntu 24.04.1 / Docker 29.10.2 / `mysql:8.0.46`（8.0.46-1.el9）。容器 `luban244-mysql`，宿主端口 13344，本次新建后保持运行。

前置：远程已有镜像；实验只创建 `luban244` 库、`account` / `tcc_branch` 两张表和 `alice` 一行数据，没有删除任何已有容器、镜像、库、表或数据。

命令形态（把 `<实验口令>` 换成创建容器时设置的 root 口令）：

```bash
ssh <host> 'docker exec -i luban244-mysql mysql -uroot -p<实验口令> --force 2>&1' \
  < production/setup.sql
ssh <host> 'docker exec -i luban244-mysql mysql -uroot -p<实验口令> --force 2>&1' \
  < production/scenarios.sql
ssh <host> 'docker exec -i luban244-mysql mysql -uroot -p<实验口令> --force 2>&1' \
  < production/failures-rerun.sql
```

- DDL 与初始化：[`production/setup.sql`](production/setup.sql)
- 正常 / 异常 / 可退场景：[`production/scenarios.sql`](production/scenarios.sql)
- 两条真实失败路径：[`production/failures-rerun.sql`](production/failures-rerun.sql)
- 原始回显：[`raw/remote-mysql-2026-12-13.txt`](raw/remote-mysql-2026-12-13.txt)

关键回显：

```text
mysql_version	isolation
8.0.46	REPEATABLE-READ
confirm_rows
1
confirm_repeat_rows
0
late_try_rows
0
cancel_rows
1
cancel_repeat_rows
0
ERROR 1062 (23000) at line 6: Duplicate entry 'f1b-b1' for key 'tcc_branch.PRIMARY'
ERROR 3819 (HY000) at line 13: Check constraint 'chk_frozen_nonneg' is violated.
```

`S5` 演示可退：`COMMIT` 前发现发错，执行 `ROLLBACK` 后余额从 850 回到 900；`S6` 把本节唯一实验行复位到 1000/0，便于重跑。

## 未验证与边界

- 没有接入 Seata、DTM 等真实 TCC 框架；生产版验证的是框架里最关键的分支表 SQL 规则，不冒充某框架的压测报告。
- 没有让协调者真的崩溃；协调者持久化一节给的是表结构和状态推进规则，恢复耗时未实测，正文不写具体秒数。
- 远程机器同时跑着其他实验容器，负载会波动；正文只把版本号、`ROW_COUNT()`、报错文本、余额这些确定值当结论。
