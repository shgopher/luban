# 31.5 事件的可靠投递 · 示例区

对应节：[31.5 事件的可靠投递](../../../v2/L2-架构风格/31-事件驱动/31.5-事件的可靠投递.md)

两层演示都在这里：原理版用纯 Go 进程内模拟三种投递语义，生产版在真实 PostgreSQL 16.4 上演示幂等落地的四条路径。

## 一、原理版：三种语义的 2 万条实验

前置：Go 1.21+（本机用 1.27.1 darwin/arm64，远程用 1.24.5 linux/amd64，结果一致）。不依赖任何中间件。

```bash
cd tools/examples/31.5-reliable-delivery && go run ./principle
```

真实回显（本机 `raw/principle-output.txt`，远程 `raw/principle-output-remote.txt`，两处逐字一致）：

```
== 1. 20000 条事件，ack 丢失 5%，消费前崩溃 2% ==
语义                          处理次数  生效次数     重复     丢失
at-most-once（先ack）              19557    19557        0      443
at-least-once（无幂等）              20963    20963      963        0
at-least-once + 幂等              20963    20000        0        0

== 2. 重复量随 ack 丢失率近似线性（无幂等）==
ack丢失率   处理次数  生效次数     重复     丢失
       5%      20963      20963      963        0
      10%      21967      21967     1967        0
      20%      23995      23995     3995        0
```

模型与数字怎么对上：

- `faults()` 用固定种子 `seed=20261213`，为每条消息掷出「消费前崩溃」（2%）与「ack 丢失」（可调）两个布尔量。三种语义**共用同一批故障**，差别只来自投递策略，所以能横向对比。
- at-most-once 先 ack 再处理：崩溃的 443 条已 ack、没处理，永久丢失；其余 19557 条各处理一次。
- at-least-once 处理完再 ack：ack 丢失的 963 条各重投一次，处理次数 20963，重复 963，零丢失。
- at-least-once + 幂等：处理次数仍是 20963（重复投递没消失），但去重表把重复挡住，业务生效恰好 20000 次、重复 0。
- 实验 2 只把 ack 丢失率改成 10%、20%，重复量近似翻倍——重复是投递语义的必然产物，不是 bug。

浮动说明：数字由固定种子决定，**不含真实随机**，任何机器、任何 Go 版本上逐字一致；改 `seed` 或 `n` 才会变。

## 二、生产版：真实 PostgreSQL 16.4 上的幂等落地

环境钉死：远程 Ubuntu 24.04.1，Docker，postgres:16.4（容器 `luban315-pg`）。SQL 全文在 `production/reliable.sql`，真实回显在 `raw/production-output.txt`。

复跑步骤（在留有该容器的那台机器上）：

```bash
docker run -d --name luban315-pg -e POSTGRES_PASSWORD=luban315 postgres:16.4
docker cp production/reliable.sql luban315-pg:/tmp/reliable.sql
docker exec luban315-pg psql -U postgres -f /tmp/reliable.sql
```

四条路径的真实结论（回显逐字见上文 raw 文件）：

| 实验 | 关键回显 | 结论 |
|---|---|---|
| 1a 无幂等 | 两次 `UPDATE 1`，余额 `2` | 同一事件投两次 = 入账两次 |
| 1b 同事务 + 去重表 | `INSERT 0 1` → `INSERT 0 0`，余额 `1` | 重复键被唯一约束挡住，恰好一次 |
| 2 去重与业务不同事务 | 去重表 `1` 行、余额 `0` | 「记了没做」，消息永久丢失 |
| 3 去重表无唯一约束 | `ERROR: there is no unique or exclusion constraint...` | ON CONFLICT 失去唯一约束就报错 |
| 4 毒消息 | 死信表 `attempts=3` 一行 | 坏消息入库、位点继续、可重放 |

失败路径两条都是真跑出来的：实验 3 的 `ERROR` 原文、实验 2 的「记了没做」数据不一致。

可退：脚本只操作 `luban315-pg` 容器内的四张临时表（`account`/`consumed`/`dead_letter`/`consumed_naive`），每条路径开头都 `DROP TABLE IF EXISTS ... CASCADE` + `TRUNCATE`，互相不污染，重跑即得干净结果；不删除容器、不删除镜像。

## 目录

- `principle/main.go` —— 原理版完整代码（固定种子、可复跑）
- `production/reliable.sql` —— 生产版完整 SQL（四条路径 + 一条真实报错）
- `raw/principle-output.txt` —— 本机原理版回显
- `raw/principle-output-remote.txt` —— 远程原理版回显（与上者逐字一致）
- `raw/production-output.txt` —— 远程生产版真实回显
