# 58.4-roadmap：演进路线图（分波排期器与 SQLite 路线图门禁）

对应节：[58.4 演进路线图](../../../v2/L5-工程效能/58-架构治理/58.4-演进路线图.md)。

两件交付物都在：原理版回答“依赖 + 容量 + 价值怎么切成三波”，生产版回答“波次、依赖、容量、退出标准怎么落成约束和门禁，改错怎么退”。

## 跑法

环境：远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic）+ Docker 29.10.2。

```bash
# 原理版：53 行 Go，只用标准库，不需要 go mod
docker run --rm -v "$PWD/principle":/work -w /work golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'

# 生产版：构建一个只装 sqlite3 的镜像（Debian 12 自带 sqlite 3.40.1）
cd production
docker build -t luban584-sqlite:3.40.1 .
docker run --rm -v "$PWD":/work -w /work luban584-sqlite:3.40.1 bash run.sh
```

`run.sh` 做三件事：用 `schema.sql` 建四张表和两条触发器 → 用 `seed.sql` 灌入 3 个波次、7 个迁移项、6 条依赖、8 条退出标准 → 依次跑 `plan.sql`（波次与容量）、`check.sql`（依赖顺序 / 容量 / 环）、`gate.sql`（退出标准门禁）。

## 真实输出

完整回显见 `raw/principle.txt`、`raw/production-env.txt`、`raw/production-run.txt`、`raw/production-failures.txt`、`raw/production-rollback.txt`。关键几行：

```
# 原理版 principle/main.go
Wave 1  抽取订单域（6 人周，价值 5）
Wave 1  统一入口网关（4 人周，价值 3）
        容量 10/10
Wave 2  订单库拆分（5 人周，价值 5）
Wave 2  消息队列迁移（4 人周，价值 4）
        容量 9/10
Wave 3  旧单体下线（3 人周，价值 5）
Wave 3  灰度发布平台（4 人周，价值 3）
Wave 3  可观测性统一（3 人周，价值 2）
        容量 10/10

# 生产版 plan.sql（SQLite 3.40.1）
wave_no  status   used  capacity  cap_check
1        planned  10    10        OK
2        planned  9     10        OK
3        planned  10    10        OK

# 生产版 check.sql（三项都应为 0）
依赖顺序违例      0
容量超标波次      0
成环或不可达项    0
```

## 失败路径

```
# 失败路径一：脏数据与悬空外键
Error: stepping, CHECK constraint failed: effort > 0 (19)
Error: stepping, CHECK constraint failed: value BETWEEN 1 AND 5 (19)
Error: stepping, FOREIGN KEY constraint failed (19)

# 失败路径二：把依赖项提前到第 1 波
依赖顺序违例      2
容量超标波次      1

# 失败路径三：退出标准没达标 / 上一波未完成
Error: stepping, 退出标准未全部达标，禁止把这一波标成 done (19)
Error: stepping, 上一波还没完成，禁止开新波 (19)
```

## 可退

```
# 第 2 波失败：标记 rolled_back，不删行
1        done
2        rolled_back
3        planned
I-03  订单库拆分   2  rolled_back
I-04  消息队列迁移 2  rolled_back

# 误操作先在事务里试跑：1 → ROLLBACK 后回到 2
I-03  1
I-03  2

# 整库改坏：备份恢复
I-01  999  →  6
items 7
```

## 清理

```bash
rm -rf /root/luban584-20261217
docker rmi luban584-sqlite:3.40.1
```