# 25.2-mvcc：版本链、快照点与长事务

对应正文：[25.2 MVCC](../../../v2/L1-分布式原理/25-并发、冲突与幂等/25.2-MVCC.md)。
两层演示都在这里：无数据库的 Go 原理版，以及 PostgreSQL 16.4 的生产版。

## 目录

| 路径 | 作用 |
|---|---|
| `principle/main.go` | 原理版：一条版本链 + 快照点，手算 RC / RR 可见性，`go run` 即可 |
| `code/run-remote.sh` | 生产版：在远程 PostgreSQL 16.4 上跑六组 SQL 实验 |
| `code/legacy-sim.py` | 旧版 Python 仿真归档，正文不再引用 |
| `raw/principle-go-run-2026-12-13.txt` | 原理版真实回显 |
| `raw/remote-full-2026-12-13.txt` | 生产版完整真实回显（六组实验 + 三条失败路径 + VACUUM 回收） |

## 跑法

原理版不需要数据库、不需要 Docker：

```bash
cd tools/examples/25.2-mvcc
GOFLAGS=-p=1 go run principle/main.go
```

生产版需要 Docker 和 `postgres:16.4` 镜像。脚本只创建容器和实验表，**不删除任何远程对象**；
重跑时换个表名：`TB=mvcc_demo_252c2 bash code/run-remote.sh`。

```bash
docker run -d --name luban252-pg -e POSTGRES_PASSWORD='<自己设一个>' \
  -e TZ=Asia/Shanghai postgres:16.4 -c shared_buffers=128MB
bash code/run-remote.sh
```

## 真实输出节选

原理版：

```text
v1 值=1 提交=0 事务=基线
v2 值=2 提交=5 事务=T1
v3 值=3 提交=8 事务=T2
T3@4 RC=1(快照=4) RR=1(快照=3)
T3@6 RC=2(快照=6) RR=1(快照=3)
T3@9 RC=3(快照=9) RR=1(快照=3)
T3 一个事务看到的值：RC=[1 2 3] RR=[1]
```

生产版（远程 PostgreSQL 16.4，表 `mvcc_demo_252c`）：

```text
 RR-A-2 first snapshot read |     100
 RR-A-3 second snapshot read |     100
ERROR:  could not serialize access due to concurrent update
 RC-B-1 first read |     200
 RC-B-2 second read |     300
 WHILE-LONG-SNAPSHOT |          1 |       2000
 AFTER-LONG-COMMIT |          1 |       2000
tuples: 2000 removed, 1 remain, 0 are dead but not yet removable
 AFTER-VACUUM |          1 |          0
ERROR:  syntax error at or near "reed"
ERROR:  canceling statement due to statement timeout
```

## 环境与浮动

- 原理版在 macOS 15.6 / Apple M1 / Go 1.x 跑过，输出与输入完全确定。
- 生产版在远程 Ubuntu 22.04 / Docker / `postgres:16.4` 容器 `luban252-pg` 上跑过，
  原始回显是 `raw/remote-full-2026-12-13.txt`。
- `pid`、`age`、`xid`、`n_dead_tup`、VACUUM 的页数会随运行环境变化；看差值和现象，不要对绝对值。
- 表中 `autovacuum_enabled=false` 是为了让 dead tuple 数字不被后台清理打乱；生产库不要随手关自动清理。
