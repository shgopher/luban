# 24.3 3PC：可复跑的原理版与生产版

对应正文：[24.3 3PC](../../v2/L1-分布式原理/24-分布式事务/24.3-3PC.md)

## 原理版：go run 就能跑

环境：macOS arm64 / Go 1.27.1（go.mod 钉 `go 1.24`），无第三方依赖。

```bash
cd tools/examples/24.3-3pc
for m in partition normal veto 2pc; do echo "=== go run main.go $m ==="; go run main.go "$m"; done
```

真实回显见 [`raw/local-go.txt`](raw/local-go.txt)。四个场景：

| 场景 | 输入 | 最终状态 |
|---|---|---|
| `partition` | preCommit 发给 C 的包被分区丢掉，协调者随后失联 | A/B=COMMITTED，C=ABORTED |
| `normal` | 三段消息全到，协调者仍失联 | 三个都 COMMITTED |
| `veto` | C 在 canCommit 回 no | 全体 ABORTED，没有进入持锁阶段 |
| `2pc` | 没有 canCommit，协调者在 prepare 后失联 | 三个都 BLOCKED |

这个程序只改内存里的状态字符串，不访问数据库；它演示的是协议规则，不是生产事务。

## 生产版：远程 PostgreSQL 16.4 的 prepare / commit prepared

环境：远程 Ubuntu 24.04.1 / Docker 29.10.2 / `postgres:16.4`（Debian 16.4-1.pgdg120+2）。
容器 `luban243pg2`：`docker run -d --name luban243pg2 --memory=512m -e POSTGRES_HOST_AUTH_METHOD=trust -p 13324:5432 postgres:16.4`，
并在容器内执行过 `ALTER SYSTEM SET max_prepared_transactions = 10` 后 `docker restart`（默认值为 0，不开就不能 prepare）。
实验只创建库表与数据，没有删除远程任何对象；同轮创建的 `luban243-mysql` 与未启动的 `luban243-pg` 也保持原样。

前置：

```bash
docker exec luban243pg2 psql -U postgres -c \
  "CREATE TABLE IF NOT EXISTS accounts(id int primary key, balance int); \
   INSERT INTO accounts VALUES(1,100),(2,100) ON CONFLICT (id) DO UPDATE SET balance=100;"
```

事务预提交（一个连接里执行，执行完连接就断开）：

```bash
docker exec luban243pg2 psql -U postgres -v ON_ERROR_STOP=1 \
  -c "BEGIN" -c "UPDATE accounts SET balance=balance-100 WHERE id=1" \
  -c "PREPARE TRANSACTION 'luban243x1'"
```

换一个连接看：决定还挂在数据库里，余额没有变。这就是 2PC 的「悬挂」窗口，数据库**不会**因为超时自行提交：

```bash
docker exec luban243pg2 psql -U postgres \
  -c "SELECT gid, prepared FROM pg_prepared_xacts" -c "SELECT * FROM accounts WHERE id=1"
```

真实回显见 [`raw/remote-2026-12-13.txt`](raw/remote-2026-12-13.txt)（`S1` / `S2`）。关键几行：

```text
 luban243x1 | 2026-12-13 09:53:20.271218+00
 id | balance
  1 |     100
```

两条真实失败路径（同一份 raw 文件 `F1` / `F2`）：

```text
ERROR:  prepared transaction with identifier "no-such-gid" does not exist
ERROR:  transaction identifier "luban243x1" is already in use
```

第一条来自 `COMMIT PREPARED 'no-such-gid'`：决定不存在时，数据库拒绝提交，不会「猜一个」。
第二条来自对同一个 gid 再次 `PREPARE TRANSACTION`：同一个决定不能被准备两次。

回滚（可退）：

```bash
docker exec luban243pg2 psql -U postgres \
  -c "ROLLBACK PREPARED 'luban243x1'" -c "SELECT gid FROM pg_prepared_xacts"
# ROLLBACK PREPARED → gid 查询结果 0 行；余额仍是 100
```

提交路径（决定由外部事务管理器给出，不是参与者超时猜的）见 [`raw/remote-commit-2026-12-13.txt`](raw/remote-commit-2026-12-13.txt)：
`COMMIT PREPARED 'luban243x2'` 后余额从 100 变成 0，随后用 `UPDATE ... SET balance=100` 复位，便于重复实验。

## 未验证与边界

- 没有跑真实的 3PC 产品：主流数据库与中间件不提供 `preCommit 超时自行提交` 开关。分区分裂的结论来自原理版状态机 + 经典协议推理，不是线上故障复盘。
- 没有在本机或远程搭 Raft 共识集群验证「复制协调者状态」的延迟与恢复时间；正文只把它作为工程方向，不给未实测的数字。
- 远程机器同时跑着别的实验容器，负载会波动；上面贴的是当次真实回显，重跑时 `prepared` 时间戳会变，余额与报错文本不会变。
