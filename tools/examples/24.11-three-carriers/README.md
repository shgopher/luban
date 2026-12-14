# 24.11 三条工程载体示例包

对应正文：[24.11 最终一致的三条工程载体：内存队列、CDC、MQ](../../../v2/L1-分布式原理/24-分布式事务/24.11-最终一致的三条工程载体.md)

三条载体共用同一套「三步骨架」：写事件 → 回查关键事务 → 顺序执行子事务 + 幂等。
两层演示分开跑，互不依赖：

| 目录 | 层 | 依赖 | 跑法 |
|---|---|---|---|
| `principle/` | 原理版：三种载体 + 同一骨架，回查过滤幽灵事件、幂等挡重复、崩溃丢事件 | 只要 Go | `cd principle && go run .` |
| `production/` | 生产版：真实 MySQL 8.0.46，回查业务表 + 唯一索引幂等 + 幽灵事件丢弃 + 可退 | Go + MySQL 8.0.46 | 见下 |

## 原理版

```bash
cd principle
go run .
```

输出（本机 Go 1.27.1 / 远程 Ubuntu 24.04 + Go 1.24.5，逐字一致）：

```text
=== 三条载体，同一套三步骨架 ===

[① 内存队列] 写入 3 条事件后进程崩溃、重启：
  崩溃前队列里 3 条；进程一挂，队列清零 → 重启后 0 条
  监测服务拿到 0 条，无从回查：
  → 实际执行 0 个子事务

[② 数据库日志 CDC] 3 条业务写，其中 o-2 回滚：
  binlog 里只有 3 条（o-2 回滚，没有事件；o-3 因位点回退出现 2 次）
  监测服务逐条回查 + 幂等：
  事件 o-1：回查=成功、幂等未命中 → 执行子事务
  事件 o-3：回查=成功、幂等未命中 → 执行子事务
  事件 o-3：幂等表命中 → 跳过（重复投递）
  → 实际执行 2 个子事务

[③ MQ 事件源] 事件写进 Broker，o-1 被重复投递 2 次：
  监测服务逐条回查 + 幂等：
  事件 o-1：回查=成功、幂等未命中 → 执行子事务
  事件 o-1：幂等表命中 → 跳过（重复投递）
  事件 o-2：回查关键事务=失败 → 丢弃（幽灵事件）
  → 实际执行 1 个子事务

=== 结论：骨架相同，差异只在事件活不活得下来、重复由谁挡 ===
```

三处关键数字：内存崩溃后执行 **0** 个（事件全丢）、CDC 靠幂等把 3 条日志压成 **2** 个子事务、MQ 靠回查把幽灵事件挡在执行 **1** 个之前。手算表见正文「原理版」节。

原始回显：`raw/local-principle.txt`、`raw/remote-principle.txt`（跨机器复现，diff 逐字一致）。

## 生产版

环境钉死：MySQL **8.0.46**、Go **1.21+**。用 Docker 起一个独立实例（端口错开，不碰已有的 MySQL）：

```bash
docker run -d --name luban2411-mysql -p 13355:3306 \
  -e MYSQL_ROOT_PASSWORD=root -e MYSQL_DATABASE=luban2411 \
  mysql:8.0.46
# 建演示用户（root 不写进代码）
docker exec luban2411-mysql mysql -uroot -proot \
  -e "CREATE USER IF NOT EXISTS 'demo'@'%' IDENTIFIED BY 'demo123'; \
      GRANT ALL ON luban2411.* TO 'demo'@'%'; FLUSH PRIVILEGES;"
export LUBAN2411_DSN='demo:demo123@tcp(127.0.0.1:13355)/luban2411?parseTime=true'
cd production
go run . setup      # 建表并清空自己的演示表
go run . commit     # 场景 A：提交一笔 PAID 订单
go run . rollback   # 场景 B：回滚一笔订单
go run . dup        # 场景 C：同一事件投递两次 → 幂等挡住
go run . ghost      # 场景 D：幽灵事件 → 回查丢弃
go run . dryrun     # 场景 E：可退开关，只回查不写库
```

默认 DSN 指向本机已有实例（`saga:saga123@tcp(127.0.0.1:13345)/luban2411`），可用 `LUBAN2411_DSN` 覆盖。程序只碰 `luban2411` 库的 `orders2411` / `applied2411` 两张表，`setup` 用 `TRUNCATE` 清自己的演示表，不删表、不动其它库。

真实回显（本机，完整版见 `raw/local-production.txt`）：

```text
=== MySQL 版本 ===
8.0.46
=== C dup（重复投递被幂等挡住）===
dup：事件 e-1 被投递两次（位点回退 / 多消费者）：
  事件 e-1 → 回查 PAID、唯一索引未命中 → 执行子事务
  事件 e-1 → 回查 PAID、唯一索引命中(1062) → 幂等跳过
  → 本次执行 1 个子事务，applied2411 共 1 行
=== D ghost（幽灵事件被回查丢弃）===
ghost：事件 e-ghost:o-ghost 到达，但业务已回滚：
  事件 e-ghost → 回查业务表 status=""（非 PAID / 不存在）→ 丢弃幽灵事件
  → 本次执行 0 个子事务，applied2411 共 1 行
=== E dryrun（可退开关）===
dryrun：只回查不写库（可退开关）：
  事件 e-1 → 回查 PAID；dryrun 只回查不写库 → 跳过
  事件 e-ghost → 回查业务表 status=""（非 PAID / 不存在）→ 丢弃幽灵事件
  → 本次执行 0 个子事务，applied2411 共 1 行
```

两条真实失败路径：`dup` 命中唯一索引 `1062`（MySQL 的重复键错误码），`ghost` 回查行不存在。可退开关 `dryrun` 只回查不写库，核对链路而不真正执行下游。

> 生产版只演示 CDC 这一条载体的落地：它是三条里唯一「不改业务代码、靠数据库日志」的一条，最容易被误以为「不丢=不重」。内存队列与 MQ 事件源的生产细节分别见 24.6 / 24.7 / 24.8 的示例区；三条的机制对比在原理版已经跑通，这里不重复造轮子。

## 会漂的数

- 生产版 `applied_at` 时间戳每次运行都不同，判据看行数和 `1062` 报错，不看具体时间。
- 附录的 binlog 事件统计与其他章共用 MySQL 实例，行数随其它实验变化，只作机制佐证。
- 原理版输出完全确定，两台机器逐字一致。
