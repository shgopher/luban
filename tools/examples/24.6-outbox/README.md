# 24.6 本地消息表：可运行示例

对应正文：[24.6 本地消息表：一份事务、一个搬运工、至少一次](../../../../v2/L1-分布式原理/24-分布式事务/24.6-本地消息表.md)。

两层演示和真实回显都在，没有伪代码：

- `principle/`：不依赖任何外部组件，`go run` 就能走完「投递失败重试→成功→重复消费去重」「三次失败转死信」「余额不足整笔回滚」三个场景。用内存 map 是为了让读者盯住状态怎么变，真实 SQL 与报错在生产层。
- `production/`：真 MySQL 8.0.46 + `database/sql` + `github.com/go-sql-driver/mysql v1.9.3`，把业务余额、`outbox246`、`consumed246` 落在三张表里。投递动作用 `UPDATE status=1` 代替真 MQ 发布（正文说明：换成真 Kafka / RocketMQ 发布时，重复点不变）。
- `raw/`：本机与远程的原始回显，文件名即环境；正文里的输出从这里摘录。

## 跑法

```bash
# 原理版：不需要 Docker / MySQL
cd principle && go run .

# 生产版：起一个 MySQL 8.0.46（本机端口 13346 未被占用时）
docker run -d --name luban246-mysql -p 13346:3306 \
  -e MYSQL_ROOT_PASSWORD=saga245root -e MYSQL_DATABASE=outbox246 \
  -e MYSQL_USER=outbox -e MYSQL_PASSWORD=saga123 mysql:8.0.46
cd production
go run .                        # 正常路径 + 重复提交撞唯一键回滚
go run . --dry-run              # 可退：只打印计划，不连库不写行
OUTBOX_DSN='outbox:saga123@tcp(127.0.0.1:1)/outbox246?parseTime=true' \
  go run .                      # 失败路径：拒连，退出码 2
```

`--dry-run` 在程序最前面返回，不连接数据库；默认 DSN 可用 `OUTBOX_DSN` 覆盖。程序只 `CREATE TABLE IF NOT EXISTS` 自己建的三张表，写入用固定账户 + `ON DUPLICATE KEY UPDATE` 钉死初值，消息 id 每次运行带时间戳，**不删任何表、行或库**。

## 真实回显

原理版（`raw/local-principle.txt`）：

```
== 场景1：投递失败2次后成功，同一消息消费两次 ==
  [事务提交后] alice=900 bob=100
  [事务提交后] 消息 m-1 status=0 retries=0
  第1轮relay：
  ✗ m-1 投递失败（第1次）：MQ 超时
  第2轮relay：
  ✗ m-1 投递失败（第2次）：MQ 超时
  第3轮relay：
  ✓ m-1 投递成功（status 0→1）
  第4轮relay：
  → 消费 m-1：alice→bob 100元（发积分）
  ↺ 消费 m-1：重复，丢弃
  [最终] alice=900 bob=100
  [最终] 消息 m-1 status=1 retries=2

== 场景2：三次都失败 → 转死信 ==
  ...
  ☠ m-2 重试3次仍失败 → DEAD + 告警
  [最终] 消息 m-2 status=2 retries=3

== 场景3：余额不足 → 整笔回滚，不写消息 ==
  transfer 返回：余额不足
  [回滚后] alice=1000 bob=0
```

生产版（`raw/local-production.txt` 与 `raw/remote-production.txt` 逐字一致；`RUN` 是每次运行的时间戳前缀，正文统一写作 `m-1` / `m-2`）：

```
== 本地事务：扣款 + 写 outbox 同一事务 ==
  提交后：alice=900 bob=100
  outbox RUN-1：status=0(NEW) retries=0

== relay 投递 + 消费端幂等 ==
  relay：投递 RUN-1 到 MQ → status=SENT(1)
  消费 RUN-1：首次消费：发积分
  消费 RUN-1：重复消息：幂等挡住，丢弃

== 重复投递窗口：status 更新失败后重发 ==
  第1轮：投递 RUN-2 成功，但 UPDATE status 失败 → 仍 NEW(0)，retries+1
  第2轮：重投 RUN-2 → status=SENT(1)
  消费 RUN-2：首次消费：发积分
  消费 RUN-2：重复消息：幂等挡住，丢弃
  outbox RUN-2：status=1(SENT) retries=1

== 失败路径1：业务重复提交撞唯一键 ==
  重复提交 RUN-1 → ERROR 1062：Error 1062 (23000): Duplicate entry 'RUN-1' for key 'outbox246.PRIMARY'
  事务回滚：alice 提交前=800 提交后=800（没有再次扣款）
```

失败路径与可退（`raw/local-fail-dsn.txt`）：

```
ERR 连接失败：dial tcp 127.0.0.1:1: connect: connection refused
退出码=2

dry-run：只打印计划，不连库、不写任何行
```

## 两端环境

- 本机：Go 1.27.1 / darwin-arm64 / MySQL 8.0.46（Docker）。
- 远程：Go 1.24.5 / linux-amd64（本机交叉编译二进制上传）/ MySQL 8.0.46（Docker `luban246-mysql`，端口 13346）。
- 两端生产版、拒连失败路径回显逐字一致；原理版两端一致。
