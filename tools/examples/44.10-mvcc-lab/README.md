# 44.10-mvcc-lab：一致性视图、当前读与长事务

对应正文：[44.10 事务与隔离级别的实现](../../../v2/L4-组件与技术/44-数据库/44.10-事务与隔离级别.md)。

九组实验，全部在远程 MySQL 8.0.46（Docker）上真跑过，回显在 `raw/`：

| 组 | 验证什么 | 实测结果 |
|---|---|---|
| 0 | 连续 `BEGIN`、语句报错不回滚、`SAVEPOINT` | 连续 BEGIN 后只剩 `关羽`；两条 `ERROR 1062`；保存点后结果 `a, c` |
| 1 | RR 下快照读 vs 当前读 | 快照读 1、1；`FOR UPDATE` 读 2 |
| 2 | RC 下同一事务两次读 | 2 → 3，每条语句重建视图 |
| 3 | 一致性快照的建立时机 | 读到 3，别人提交后再读仍是 3 |
| 4 | 幻读 | 快照读 `count=3`，当前读 `count=4` |
| 5 | 写偏斜 | 两个事务都读到在岗 2 人、都提交，终态 0 人 |
| 6 | `FOR UPDATE` 修复写偏斜 | 第二个事务 3 秒后 `ERROR 1205` |
| 7 | 失败路径 | `ERROR 1231`（隔离级别名拼错）、`ERROR 1205`（锁等待超时） |
| 8 | 长事务与 HLL | 基线 1 → 老视图期间 201 → 提交后 10 秒内仍 203~205 |

原理版 Go 代码在 `principle/main.go`，`GOFLAGS=-p=1 go run principle/main.go` 的输出在 `raw/principle-go-run-2026-12-13.txt`。

## 跑法

需要 Docker Desktop 和 `mysql:8.0` 镜像；脚本里全部通过 `docker exec` 执行，不要求宿主机装 mysql 客户端。

```bash
cd tools/examples/44.10-mvcc-lab
GOFLAGS=-p=1 go run principle/main.go   # 原理版，不需要 Docker
bash code/run.sh                        # 本地 Docker，默认端口 33199
PORT=33299 bash code/run.sh             # 端口被占用时换一个
```

远程版（按项目约定**不删除任何远程对象**）：先在远程创建一次容器 `luban4410-mysql`，之后只往里写实验库，不删容器、不清数据：

```bash
ssh root@<server> 'docker run -d --name luban4410-mysql -e MYSQL_ALLOW_EMPTY_PASSWORD=yes \
  mysql:8.0.46 --innodb-buffer-pool-size=128M --innodb-page-size=16384'
ssh root@<server> 'mkdir -p /root/luban4410'
scp code/{01-init.sql,03-tx-control.sql,run-remote.sh} root@<server>:/root/luban4410/
ssh root@<server> 'bash /root/luban4410/run-remote.sh'
```

正文数字来自远程版 2026-12-13 的运行，原始回显 `raw/remote-full-2026-12-13.txt`、`raw/remote-purge-controlled-2026-12-13.txt`。`trx_id`、HLL 基数、thread_id 每次都不同，看差值和现象，不要对绝对值。

## 关键实现：别在“初始化中的临时实例”上写数据

`mysql:8.0` 镜像启动时会先跑一个临时实例做初始化，它也能响应 `mysqladmin ping`，但不监听 TCP。用 ping 当就绪条件，初始化脚本会写进临时实例，随后临时实例关闭，数据全丢，还会看到 `Lost connection during query`。脚本的探活条件是**正式实例的 TCP 端口**：

```bash
docker exec "$NAME" mysql -h127.0.0.1 -P3306 -uroot -e 'select 1'
```

## 真实输出

正文引用的全部数字来自远程版 2026-12-13 运行：`raw/remote-full-2026-12-13.txt`（九组实验完整回显）、`raw/remote-purge-controlled-2026-12-13.txt`（HLL 对照）、`raw/principle-go-run-2026-12-13.txt`（Go 原理版）。关键几行：

```text
RR-2 A 快照读	1
RR-4 A 再快照读	1
RR-5 A 当前读 for update	2
RC-2 A 读	2
RC-4 A 再读	3
PH-5 A 当前读 count for update	4
WS-A2 读到在岗人数	2
WS-B2 读到在岗人数	2
WS-最终在岗人数	0
ERROR 1205 (HY000): Lock wait timeout exceeded; try restarting transaction
History list length 1
History list length 201
```

读数：

- RR 的两次快照读都是 1，`FOR UPDATE` 读到 2；RC 是 2 → 3；`START TRANSACTION WITH CONSISTENT SNAPSHOT` 读到 3，别人提交后再读仍是 3。
- 幻读：快照读两次 3 行，`FOR UPDATE` 数出 4 行——「看不见」不等于「阻止插入」。
- 写偏斜：两个事务都读到 2 人在岗、都提交，终态 0；加 `FOR UPDATE` 后第二个事务等 3 秒收到 `ERROR 1205`。
- 长事务：A 只读不写也把 200 个更新事务的 undo 钉在 history list 上，HLL 1 → 201；A 提交后 10 秒内仍 203~205，稍后观测到 0，purge 何时追上没有固定时间。

## 环境与浮动

- MySQL 8.0.46，`innodb_buffer_pool_size=128M`，`innodb_page_size=16384`，默认隔离级别 RR。
- `History list length`、`trx_id`、`CONNECTION_ID()` 每次跑都不同；关注「有长视图」和「无长视图」的差值与现象，不要对绝对值。
- 远程容器启动带 `TZ=Asia/Shanghai`，`trx_started` 是容器本地时间；本地 `run.sh` 起的容器用 UTC，比北京时间晚 8 小时。
- 第 8 组的 200 个更新事务在脚本里用循环生成，跑完约 10 秒。
