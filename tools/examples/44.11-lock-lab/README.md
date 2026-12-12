# 44.11-lock-lab：把「加锁规则」跑成 `data_locks` 里的行

[44.11 锁：行锁、间隙锁、意向锁、死锁](../../../v2/L4-组件与技术/44-数据库/44.11-锁.md) 的配套实验：一条命令起 MySQL 8.0.46，用真实并发会话复现七个锁现场，并直接读 `performance_schema.data_locks` / `data_lock_waits`。

## 里面有什么

| 路径 | 作用 |
|---|---|
| `code/run.sh` | 七个场景的编排脚本（fifo 喂并发会话） |
| `code/schema.sql` | 建表 `t(id PK, c KEY, d)` 六行、唯一键表 `tu` 四行 |
| `code/queries.sql` | 判读锁现场的三条查询 |
| `principle/main.go` | 原理版：等待图 + 死锁检测 + 间隙锁，`go run main.go` 可跑，不依赖 MySQL |
| `principle/locks.go` | 悲观锁 / 乐观锁的最小 GORM 表达（示意，需 GORM 环境） |
| `raw/01-seven-scenes.txt` | 七个场景的真实回显（远程 MySQL 8.0.46） |
| `raw/02-timing-fix.txt` | 场景 1/3/7 补测回显（死锁 1213、两阶段锁耗时） |

## 跑法

```bash
cd tools/examples/44.11-lock-lab
bash code/run.sh            # 默认端口 33199
PORT=33200 bash code/run.sh # 端口被占时换一个
cd principle && go run main.go   # 原理版，单独可跑
```

前置条件：

- Docker（`mysql:8.0.46` 镜像，本机或远程均可）；
- 宿主机有 `mysql` 命令行客户端（脚本用 `--protocol=TCP` 连容器）；
- `python3`（只算耗时差）、`mkfifo`（并发会话喂 SQL）、bash（不能用 `sh`）。

脚本动作：起容器（同名已存在则复用，**不删除**）→ 等就绪 → 灌 `schema.sql` → 跑 7 个场景 → 打印 `data_locks`。按项目约定，实验结束**保留容器与库**，不做清理；要换一套干净数据，重跑脚本时它会先 `DROP/CREATE` 重置 `lab.t`。

## 环境

| 项 | 值 |
|---|---|
| 版本 | MySQL `8.0.46`（镜像 `mysql:8.0.46`） |
| 隔离级别 | `REPEATABLE-READ`（默认） |
| `binlog_format` | `ROW`（8.0 默认） |
| `innodb_buffer_pool_size` | 128M |
| `innodb_page_size` | 16384（默认） |
| 数据量 | 表 `t` 六行（场景 4 临时加一行成七行），表 `tu` 四行 |

## 真实输出（远程 8.0.46 实测节选）

```text
8.0.46  REPEATABLE-READ  ROW  128.00000000  16384

########## 场景 1：select ... for update 在非唯一索引 c 上 ##########
1884    c       X,GAP            GRANTED  10, 10
1884    c       X                GRANTED  5, 5
1884    PRIMARY X,REC_NOT_GAP    GRANTED  5
-- 谁在等谁 --
1885    c       X,GAP,INSERT_INTENTION  1884  X,GAP  10, 10

########## 场景 2：update 唯一索引存在 vs 不存在 ##########
-- id=10（存在）--  1926  PRIMARY  X,REC_NOT_GAP  GRANTED  10
-- id=7（不存在）-- 1972  PRIMARY  X,GAP          GRANTED  10

########## 场景 4：delete 带不带 limit ##########
-- [无 limit] 记录锁行数 -- 5
-- [limit 2] 记录锁行数 --  4

########## 场景 6：where 无索引的 update ##########
PRIMARY X 0 / 5 / 10 / 15 / 20 / 25 / supremum pseudo-record   -- 共 7 条

########## 场景 7：两阶段锁顺序 ##########
-- [first] B 等待 id=5：1.77s
-- [last]  B 等待 id=5：0.07s
```

场景 3 的唯一键冲突死锁：`ERROR 1213 (40001): Deadlock found when trying to get lock`（完整回显见 `raw/02-timing-fix.txt`）。

## 怎么读这些输出

| 观察 | 含义 |
|---|---|
| `X,GAP` + `LOCK_DATA=10, 10` | 索引 `c` 上 `(5,10)` 这个间隙锁；`LOCK_DATA` 取「右边界记录」 |
| `X` + `LOCK_DATA=5, 5` | 不是 `REC_NOT_GAP`，就是 next-key lock `(0,5]`（间隙 + 行锁合一） |
| `X,REC_NOT_GAP` | 只有行锁没有间隙；唯一索引等值命中的退化结果 |
| `X,GAP,INSERT_INTENTION` | 插入意向锁被间隙锁挡住——`insert` 阻塞的直接证据 |
| `S` + `WAITING` | 唯一键冲突时申请的共享 next-key lock 正在排队 |
| `ERROR 1213` | 死锁检测挑了一个牺牲者；本次是 C |
| `supremum pseudo-record` | 索引末尾那个假记录，防止在最大记录之后插入 |

## 浮动与合成说明

- 场景 7 的两个耗时是**等待时长**，随机器负载漂：本次远程 8.0.46 实测 `1.77s / 0.07s`（约 25 倍），本机另一次是 `2.37s / 0.28s`，早期还有 `1.84s / 0.07s`。看**比值**，不要看绝对值。
- 场景 3 里 A 已插入 `c=5` 拿到 `X,REC_NOT_GAP`，B、C 各一条 `S WAITING`；A 回滚后 B、C 互等插入，死锁牺牲者是后到的一方（本次是 C）。
- 事务 id（第一列）每次都不同；场景 4/5/6 的记录按 `LOCK_DATA` 排序，稳定可比。
- 本次实测的远程容器 `luban4411-mysql` 与库 `lab` 按项目约定保留，未删除任何对象。
