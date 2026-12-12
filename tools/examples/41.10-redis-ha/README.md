# 41.10 Redis 可靠性与高可用：示例区

对应正文：[41.10 Redis 可靠性与高可用：数据不丢的边界](../../../v2/L4-组件与技术/41-缓存/41.10-Redis可靠性与高可用.md)

本目录四部分：`real-tests.sh` 是正文全部实测数字的复跑脚本；`01-async-replication-loss` 是**原理版**（不装 Redis 也能跑，纯 Go 模拟异步复制的丢数窗口）；`02-failover-demo` 是**生产版**（真实 Redis 主从 + 哨兵 + go-redis 客户端的故障切换，含切主后拒写锁死的完整复盘）；`03-prod-config` 是正文「可以直接抄的配置」那节的原文件与自检脚本。

环境：Redis 8.10.2（Homebrew，macOS / Apple Silicon）、Go 1.27.1、`github.com/redis/go-redis/v9 v9.5.1`。

## real-tests.sh：正文数字的出处

```bash
./real-tests.sh
```

一次跑完六组读数（每组的用途见正文对应小节）：

| 段 | 量什么 | 正文位置 |
|---|---|---|
| ① | `always` vs `everysec` 的 SET 吞吐与 p50 | AOF 三档 |
| ② | RDB / 纯命令 AOF / 混合 的体积与启动耗时（20 万 key） | RDB 与 AOF |
| ③ | `latest_fork_usec`（重写时 fork 阻塞多久） | AOF 重写 |
| ④ | `repl-backlog-size` 默认值 | 主从复制 |
| ⑤ | 从库冻结 5 秒 + 10 万条写，落后多少字节 | 复制延迟 |
| ⑥ | `min-replicas-to-write 1` 的拒写行为 | 脑裂 |

本机实测输出（2026-12-12）：

```
== ① always vs everysec（redis-benchmark，1 万条 SET，20 并发） ==
-- appendfsync always --
SET: 2498.75 requests per second, p50=7.895 msec
-- appendfsync everysec --
SET: 84745.77 requests per second, p50=0.183 msec
== ② 体积与加载耗时（dbsize=200000） ==
RDB 文件体积：3223332 B
混合 AOF 目录体积：3152KB（base 为 RDB 格式 + 增量）
纯命令 AOF 目录体积：7896KB
-- 用 RDB 启动 --
加载耗时 0.058s
-- 用混合 AOF 启动 --
加载耗时 0.059s
== ③ 重写耗时与 fork 耗时（INFO 读数，重启前取） ==
latest_fork_usec:665
== ④ repl-backlog-size 默认值 ==
1) "repl-backlog-size"
2) "1048576"
基线：master=450422 slave0=450422
== ⑤ 从库冻结 5 秒 + 10 万条写（同一时刻两侧读数） ==
主库 master_repl_offset=4950445
主库视角 slave0 offset=450422
落后 4500023 字节
-- 解冻后追平的 slave0（冻结 5s，等 6s 再读）--
slave0:ip=127.0.0.1,port=6411,state=online,offset=4950711,lag=0,io-thread=0
== ⑥ min-replicas-to-write = 1 的拒写行为 ==
-- 从库在线 --
OK
-- 从库下线（shutdown nosave） --
-- 再写一次 --
NOREPLICAS Not enough good replicas to write.
== 实测结束 ==
```

### 会漂的数字

- ① 的吞吐随机器负载浮动：`always` 在 6 次复跑里落在 2,400–2,600 rps，`everysec` 落在 7.0 万–8.8 万 rps，比值 27–36 倍。**正文写的是区间，不是某一次的数。**
- ② 的体积对同一份数据是稳定的（脚本用 `--pipe` 精确灌 20 万个 key，`dbsize` 恒等于 200000）；启动耗时在 50–70 毫秒之间抖动，二三十毫秒的差异属正常。
- ③ 的 `latest_fork_usec` 每次重写都在变（本机 494–2,551 微秒）。
- ⑤ 的「落后字节数」取决于冻结期间主库写了多少：脚本固定灌 10 万条，所以稳定在 4,500,023 字节；换成别的写入量会变。
- ⑥ 第一次写必须在从库 `state=online` 之后，脚本里加了等待循环；否则量到的是「环境没就绪」，不是「拒写保护」。

## 01-async-replication-loss：异步复制丢数窗口（原理版）

```bash
cd 01-async-replication-loss && go run .
```

本机实测输出：

```
异步复制：已确认 24 条，丢失 2 条（丢的是最后 120ms 内的写入）
同步复制：同样时长只确认 8 条（吞吐约 5 条/秒 vs 异步 20 条/秒）
结论：异步复制省下的延迟，正是宕机瞬间「已确认但未复制」的丢数窗口。
```

输出完全确定（纯算术模拟，无随机），复跑数字不变。参数（写间隔、复制延迟、宕机时刻）在 `main.go` 顶部的 const 区，改了重跑即可换场景。

## 02-failover-demo：主从 + 哨兵 + 客户端故障切换（生产版）

四个终端（或四个窗口）：

```bash
# 终端 1：起环境（主库 6410、从库 6411、哨兵 26379；脚本会等从库 online 再返回）
./setup.sh
# --- 主从状态 ---
# role:master
# connected_slaves:1
# --- 哨兵盯的主库 ---
# 1) "127.0.0.1"
# 2) "6410"

# 终端 2：跑客户端（每 200ms 写一条，共 60 条）
go run ./client

# 终端 3：约 4 秒后杀主库
redis-cli -p 6410 shutdown nosave

# 终端 4：等哨兵切完（约 3 秒）后，把旧主库拉回来当从库
./recover.sh

# 收尾
./teardown.sh
```

### 本机实测客户端输出（故障切换窗口）

```
i=13  ✓（耗时 1ms）
i=14  ✗ context deadline exceeded（耗时 3.001s）
redis: 2026/12/12 15:21:54 sentinel.go:706: sentinel: new master="mymaster" addr="127.0.0.1:6411"
i=15  ✗ NOREPLICAS Not enough good replicas to write.（耗时 136ms）
i=16  ✗ NOREPLICAS Not enough good replicas to write.（耗时 1ms）
...（i=17 到 i=49 全是 NOREPLICAS）
i=50  ✓（耗时 0s）
i=51  ✓（耗时 0s）
...（i=52 到 i=60 全部 ✓）

共 60 条：成功 24，失败 36
失败窗口：第 1 次失败到最后一次失败约 10.2s
```

### 这次演练到底发生了什么

1. 15:21:51 杀掉主库 6410。
2. 哨兵 `PING` 连续失败超过 `down-after-milliseconds`（本配置 2 秒）→ 主观下线 → 拉票到 quorum（1）→ 客观下线。
3. 15:21:54 哨兵把 6411 提为新主，客户端日志打出 `new master ... 6411`。**判定加选主约 3 秒。**
4. 15:21:54 起 `NOREPLICAS` 拒写：新主 6411 手下没有任何健康从库，而它身上也配了 `min-replicas-to-write 1`。
5. 约 15:22:02 `recover.sh` 把 6410 作为从库挂回 6411，`connected_slaves:1` 恢复，写从 `i=50` 起全部成功。

**这就是「拧紧第二道闸的代价」在真实环境里的样子**：拒写保护防住了脑裂，但在「主 + 1 从」的架构里，切主会把唯一那个从库变成主，新主立刻失去写能力，直到旧主回来。生产上要么主 + 2 从，要么让旧主自动重启并加回集群。

### 第二条失败路径：从库没就绪就开写

`setup.sh` 如果没有等 `state=online` 就返回，客户端第一条写就会拿到 `NOREPLICAS`，60 条全废（本机第一次跑就是这样）。现象与「切主后拒写」完全一样，区别只在 `INFO replication` 里从库是 `wait_bgsave` 还是根本不存在。生产上等价的场景是 Redis 刚重启、从库正在全量同步——**这不是故障，是保护在起作用，但它会打穿「重启即恢复」的预期**。

### 演示版与生产的差异（必读）

- 哨兵只起了 **1 个**，quorum 配 1——演示环境图省事；生产必须 3 个起（正文「哨兵」一节：2 个哨兵等于没有高可用）。
- 演示节点都是 `127.0.0.1`；生产里哨兵与主从跨机器，客户端要保证**能同时连到哨兵网和新主**，`sentinel announce-ip` 相关配置见 Redis 官方文档。
- `min-replicas-to-write` 同时设在主从两个节点（`setup.sh` 里有注释）：**该参数只在节点「当主」时生效**，只设主库的话，故障切换后新主是不设防的。
- 附带的验证：新主 6411 只剩一个 `state=online` 的从库（6412）时，`SET` 返回 `OK`；一个都没有时返回 `NOREPLICAS`。拒写闸只认「有几个健康从库」，不认别的。

## 03-prod-config：一份可以直接抄的配置 + 自检

```bash
cd 03-prod-config && ./check.sh
```

`redis.conf` 是正文「一份可以直接抄的配置文件」那段的原文件（`appendonly yes` / `appendfsync everysec` / `aof-use-rdb-preamble yes` / `repl-backlog-size 64mb` / `save 3600 1`，`min-replicas-to-write` 故意注释掉）。`check.sh` 起一个按它跑的实例，逐项确认保护真开着，再演练一次热退。

本机实测输出：

```
-- 持久化三问 --
appendfsync everysec
aof_enabled:1
aof_last_bgrewrite_status:ok
aof_last_write_status:ok
-- 复制缓冲 --
repl-backlog-size 67108864
role:master
connected_slaves:0
-- 拒写保护（这一份默认没开）--
min-replicas-to-write 0
-- 真写一条 --
OK
(integer) -1
-- 热退：关 AOF 追加，文件保留 --
OK
aof_enabled:0
OK
-- 结束 --
```

注意最后两行：`config set appendonly no` 之后 `aof_enabled` 变 0、文件还在、写仍成功——退得掉，但退掉之后不再受 AOF 保护。

## 环境

- Redis 8.10.2（Homebrew，macOS / Apple Silicon）
- Go 1.27.1；依赖 `github.com/redis/go-redis/v9 v9.5.1`（go.mod / go.sum 在 02 目录）
- 端口：6402 / 6403 / 6405 / 6406 / 6407 / 6410 / 6411 / 26379 / 6430；运行状态只写 `/tmp/redis-4110-tests`、`/tmp/redis-ha-demo`、`/tmp/redis-prod-conf`，`teardown.sh` 与 `check.sh` 各自清场
