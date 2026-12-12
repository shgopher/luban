# 41.4 生产版：真实 Redis + MySQL 主库 + 延迟 5 秒的副本

对应节：[41.4 缓存一致性策略](../../../v2/L4-组件与技术/41-缓存/41.4-缓存一致性策略.md)

这一版把「脏缓存」放进真实组件里跑：Redis 保存价格，MySQL 主库是唯一真相，
另外起一个 `SOURCE_DELAY=5` 的延迟副本，把「从库追不上主库」这件事放大到肉眼可见。

## 前置

| 组件 | 版本 | 地址 | 怎么起 |
|---|---|---|---|
| Redis | 8.10.2（`redis-stack-server:7.4.0-v3` 也可以） | `127.0.0.1:6393` | `redis-server --port 6393` |
| MySQL 主库 | 26.7.0 | `127.0.0.1:33061` | 已有实例 |
| MySQL 延迟副本 | 26.7.0 | `127.0.0.1:33062` | `mysqld` + `SOURCE_DELAY=5`，见下 |

建库建表（在主库执行，副本会跟着复制过去）：

```sql
CREATE DATABASE IF NOT EXISTS demo41_4;
CREATE TABLE demo41_4.product (
  id BIGINT PRIMARY KEY,
  name VARCHAR(64) NOT NULL,
  price INT NOT NULL,
  version BIGINT NOT NULL DEFAULT 1
);
INSERT INTO demo41_4.product (id,name,price,version) VALUES (42,'机械键盘',89,2);
```

开主从复制（主库要 `log_bin=ON`、GTID 模式；副本是同一个 mysqld 二进制新起一个 `datadir`）：

```sql
-- 主库：建复制账号
CREATE USER 'repl'@'%' IDENTIFIED BY 'replpass';
GRANT REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO 'repl'@'%';

-- 副本（33062）：SOURCE_DELAY=5 就是「每条变更故意晚 5 秒才执行」
CHANGE REPLICATION SOURCE TO
  SOURCE_HOST='127.0.0.1', SOURCE_PORT=33061,
  SOURCE_USER='repl', SOURCE_PASSWORD='replpass',
  SOURCE_AUTO_POSITION=1, SOURCE_DELAY=5;
START REPLICA;
```

## 跑法

```bash
$ go run . -scenario=all      # 依次跑 order / lag / delfail / cas
$ go run . -scenario=lag      # 只跑主从延迟
```

## 真实输出（本机 macOS + Apple M1，Go 1.27 实测）

```
== ①②③ 四种顺序，读请求都在写库过程中到达（读主库）==

  +0    写: 删缓存                 DEL product:42
  +6    读: miss→主库             db price=89 ver=2
  +18   读: 回填                  cache price=89 ver=2
  +26   写: 写库完成                price=79 ver=3
① 先删缓存 → 写库
  → 主库 price=79 ver=3 | cache price=89 ver=2 | ✗ 脏，TTL 剩 30s

  +5    读: miss→主库             db price=89 ver=2
  +11   写: 写库完成                price=79 ver=3
  +11   写: 删缓存                 DEL product:42
  +16   读: 回填                  cache price=89 ver=2
② 先写库 → 删缓存
  → 主库 price=79 ver=3 | cache price=89 ver=2 | ✗ 脏，TTL 剩 30s

  +6    读: miss→主库             db price=89 ver=2
  +11   写: 写库完成                price=79 ver=3
  +11   写: 第一次删                DEL product:42
  +17   读: 回填                  cache price=89 ver=2
  +52   写: 第二次删                DEL product:42
③ 写库 → 删 → 延迟 40ms 再删
  → 主库 price=79 ver=3 | cache <空>（下次读会回源）| ✓ 一致

== ④ 主从延迟：写主库 → 读副本 → 回填旧值，旧值一直活到 TTL ==

  +3    写: 主库已提交               price=79 ver=3
  +4    读: miss→从库             db price=89 ver=2
  +15   读: 回填                  cache price=89 ver=2
④-a 写完之后立刻读（从库）
  → 主库 price=79 ver=3 | cache price=89 ver=2 | ✗ 脏，TTL 剩 6s

   缓存里这条旧值还能活 6s；主库已经是 79 了，用户在这段时间里看到的都是 89

   TTL 到期后 cache 还在吗：exists=false（{0 0}）
  +6320 读: miss→从库             db price=79 ver=3
  +6332 读: 回填                  cache price=79 ver=3
④-b TTL 到期后重读
  → 主库 price=79 ver=3 | cache price=79 ver=3 | ✓ 一致

== ⑤ 删缓存失败：写库成功、删缓存失败，脏值一直活到 TTL ==

  +1    读: miss→主库             db price=89 ver=2
  +12   读: 回填                  cache price=89 ver=2

  +14   写: 主库已提交               price=79 ver=3
  +82   写: 第 1 次删缓存            err=dial tcp 127.0.0.1:6399: connect: connection refused
  +208  写: 第 2 次删缓存            err=dial tcp 127.0.0.1:6399: connect: connection refused
  +421  写: 第 3 次删缓存            err=dial tcp 127.0.0.1:6399: connect: connection refused
  ⚠ 告警：缓存删除连续失败 3 次，key=product:42 已进重试队列（进程一重启，队列就没了）
   最后一次错误：dial tcp 127.0.0.1:6399: connect: connection refused

⑤ 写库成功 + 删缓存失败
  → 主库 price=79 ver=3 | cache price=89 ver=2 | ✗ 脏，TTL 剩 29s

   脏值的寿命 = TTL = 29s。不设 TTL 的缓存，这一条会活到下一次写。

== ⑥ 版本号 CAS 回填：慢读的旧值不再覆盖新值 ==

-- 裸 SET（不比较版本） --
  +0    慢读: 读到                 db price=89 ver=2
  +13   写: 写库完成                price=79 ver=3
  +14   写: 更新缓存                cache price=79 ver=3
  +61   慢读: 回填                 cache price=89 ver=2
  结果
  → 主库 price=79 ver=3 | cache price=89 ver=2 | ✗ 脏，TTL 剩 30s

-- Lua 比版本后 SET --
  +0    慢读: 读到                 db price=89 ver=2
  +14   写: 写库完成                price=79 ver=3
  +14   写: 更新缓存                cache price=79 ver=3
  +61   慢读: 回填被拒               缓存已是更新版本，ver=2 丢弃
  结果
  → 主库 price=79 ver=3 | cache price=79 ver=3 | ✓ 一致
```

副本确实在延迟（`SQL_Delay: 5`，同一秒读从库还是旧值）：

```
# mysql -h127.0.0.1 -P33062 -uroot -E -e "SHOW REPLICA STATUS" | grep -E "Replica_IO_Running|Replica_SQL_Running|Source_Port|SQL_Delay"
                  Source_Port: 33061
           Replica_IO_Running: Yes
          Replica_SQL_Running: Yes
                    SQL_Delay: 5

# 主库:  79  3      ← 刚提交
# 从库:  89  2      ← 同一秒，还在延迟里
# 6 秒后从库: 79  3  ← 追平
```

Redis 里那一份脏值，可以用 `redis-cli` 直接看：

```
$ redis-cli -p 6393 GET product:42
"2|89"                       # 版本 2、价格 89（主库已经是版本 3、价格 79）
$ redis-cli -p 6393 TTL product:42
(integer) 29                 # 这条脏值还能活 29 秒
```

## 哪些数会漂

- `+Nms` 跟机器负载浮动 ±10ms，但每段的**先后顺序**由代码里的 `sleep` 钉死，结论不漂；
- `TTL 剩 Ns` 取决于跑的时刻，`⑥` 的 `61ms` 会在 55–70ms 之间浮动；
- `④` 的 6 秒 TTL 是本节故意调小的，生产里通常 300s 起——本文正文写清了为什么要调小。
