# 49.3 分布式缓存一致性实测（双 PDP + Redis Pub/Sub + 版本号 + 全量对账）

> 目的：把正文「未验分布式缓存一致性」这条边界补成可复跑的真实证据。
> 时间：2026-12-10（Asia/Shanghai）。全部数字来自本机 `bash run.sh` 的一次完整运行，
> 原始输出在 `dist/out/`，不是“预期值”。

## 0. 一句话结论

| 场景 | 实测结果 |
|---|---|
| A 正常发布，通知送达 | 发布 → 两节点生效 **0.735–1.012 ms**（3 轮 × 2 节点 = 6 个样本，中位 **0.943 ms**） |
| B 订阅连接被真实杀掉，通知丢失 | 陈旧窗口 **79.4 ms / 168.6 ms**（两节点相位不同），窗口内错误判定 21 / 11 次；200 ms 版本轮询兜底 |
| C 关闭轮询 + 订阅丢失 | 陈旧 **2823.5 ms**，期间“本应放行却拒绝” **523 次**（5 ms 一次请求）；3 s 全量对账收敛 |
| D 坏快照（半截 JSON） | 两节点均 `keep_old_snapshot`，继续用 v1 服务；坏版本发布后 0.6 s 内重试 5 次均失败、告警一次；v3 修复后 **0.9 ms** 生效 |

## 1. 环境

| 项 | 实测值 |
|---|---|
| 机器 | Apple M1 / 8 GB / macOS 15.6（Darwin 24.6.0）/ arm64 |
| Go | `go version go1.27.1 darwin/arm64` |
| Redis | `redis-server v=8.10.2 sha=00000000:1 malloc=libc bits=64 build=764b3e45065a66fb` |
| Redis 启动参数 | `--port 6390 --bind 127.0.0.1 --dir .cache/redis-49-3 --save '' --appendonly no`（关闭落盘） |
| Redis 客户端 | `github.com/go-redis/redis/v8 v8.11.4`（真实客户端；本机模块缓存里没有 v9，`redigo` 也没有） |
| 网络 | 本机回环 `127.0.0.1`，两节点同机不同端口 |

`out/00-env.txt` 原文：

```text
go version go1.27.1 darwin/arm64
Redis server v=8.10.2 sha=00000000:1 malloc=libc bits=64 build=764b3e45065a66fb
arm64
redis_version:8.10.2
os:Darwin 24.6.0 arm64
arch_bits:64
```

## 2. 架构与换快照路径

```text
             控制面（单进程命令，模拟权限中心发布）
        ┌──────────────────────────────────────────────┐
        │ permctl seed / update                        │
        │  Lua 原子：INCR policy:version               │
        │            SET  policy:rows <json>           │
        │  PUBLISH policy.changed <version>            │
        └───────────────────┬──────────────────────────┘
                            │
                    Redis 8.10.2 :6390
        ┌───────────────────┴──────────────────────────┐
        │ policy:version  全局递增整数                  │
        │ policy:rows     JSON {grants, bindings}       │
        │ policy.changed  Pub/Sub 频道（只带版本号）     │
        └───────────┬───────────────────────┬──────────┘
                    │                       │
          ┌─────────▼─────────┐   ┌─────────▼─────────┐
          │ PDP :18091        │   │ PDP :18092        │
          │ 本地不可变快照 vN │   │ 本地不可变快照 vN │
          │ atomic.Value 指针 │   │ atomic.Value 指针 │
          └─────────┬─────────┘   └─────────┬─────────┘
                    │ 三条换快照链路（谁先到谁换）  │
                    ├─ ① 订阅 policy.changed：毫秒级，可能丢
                    ├─ ② 每 200ms 读一次 policy:version：轻量兜底
                    └─ ③ 每 3s 无条件全量读 policy:rows：最终兜底

  判定：GET /authz?sub=&obj=&act=  →  只读本地快照，不碰 Redis
```

换快照的实现约束（对应正文「失败路径 C」）：

- 策略数据只存在于 `policy-seed.json`（控制面镜像）和 Redis；PDP 二进制里没有策略行，启动与运行时都只从 Redis 读；
- 快照是**不可变对象**：`grant/binding` 在构建时转成只读 map；
- 先在旁路 `MGET version+rows → json.Unmarshal → 校验`，成功后才 `atomic.Value.Store`；
- 任何一步失败都 `return`，旧指针不动，日志打 `action=keep_old_snapshot`；
- 轮询只在 `remoteVersion > localVersion` 时加载；对账每 3 s 无条件重建（版本相同也比对 digest）。

## 3. 复跑入口

```bash
cd tools/examples/49.3-permission-center/dist
bash run.sh
```

`run.sh` 做这些事：设 `GOFLAGS=-mod=mod GOMODCACHE=... GOCACHE=...` → `go build` → 杀掉 6390/18091/18092 的占用 →
删 `.cache/redis-49-3` 重起 Redis（`--save ''`）→ 依次跑 A/B/C/D → 输出 `out/summary.txt` → trap 杀掉 PDP 与 Redis。
Redis 数据先 `FLUSHALL`，每场景重新 `seed`，可重复执行。

## 4. 场景 A：正常发布，两个节点都收敛

### 命令

```bash
./permctl seed
./permctl pdp -addr :18091 -redis 127.0.0.1:6390 -poll 200ms -reconcile 3s
./permctl pdp -addr :18092 -redis 127.0.0.1:6390 -poll 200ms -reconcile 3s

curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"
./permctl measure -nodes 18091,18092 -rounds 3 -timeout 5s
```

`measure` 的真实做法：两节点各起一个 1 ms 间隔的 HTTP 探针 → 记录 `publish` 前的 `t0` →
执行 `update`（Lua 写版本 + rows，再 `PUBLISH`）→ 找每个节点**第一条 `version==新版本` 且判定符合预期**的响应 →
`响应完成时间 - t0`。所以数字包含探针 1 ms 粒度，是“发布到生效”的上界。

### 真实输出

发布前两节点都是 v1、拒绝：

```text
$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"
{"allowed":false,"version":1,"sub":"u-alice","obj":"invoice","act":"read","snapshot_age_ms":168,"latency_us":7}
$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"
{"allowed":false,"version":1,"sub":"u-alice","obj":"invoice","act":"read","snapshot_age_ms":88,"latency_us":11}
```

三轮授权/撤权：

```text
measure nodes=http://127.0.0.1:18091,http://127.0.0.1:18092 sub=u-alice obj=invoice act=read rounds=3
round version expect change                                         publish->effective (ms)
1     2       true   grant manager:invoice:read                     http://127.0.0.1:18091=0.936  http://127.0.0.1:18092=0.950
2     3       false  revoke manager:invoice:read                    http://127.0.0.1:18091=1.008  http://127.0.0.1:18092=1.012
3     4       true   grant manager:invoice:read                     http://127.0.0.1:18091=0.769  http://127.0.0.1:18092=0.735
```

节点日志证明走的是通知而不是轮询（`source=notify`，200 ms 轮询没来得及触发）：

```text
2026/12/10 11:28:01.637128 event=notify version=2 local=1
2026/12/10 11:28:01.637389 event=snapshot_applied source=notify version=2 old_version=1 rows_bytes=443 digest=738b87d5ab0e took_ms=0.237
```

最终两节点 `/status` 都是 v4：

```text
{"node":":18091","version":4,"snapshot_age_ms":32,"digest":"738b87d5ab0e","checks":70,"reload_ok":4,"reload_fail":0,"subscription_ok":true,"poll_every_ms":200,"reconcile_every_ms":3000}
{"node":":18092","version":4,"snapshot_age_ms":46,"digest":"738b87d5ab0e","checks":70,"reload_ok":4,"reload_fail":0,"subscription_ok":true,"poll_every_ms":200,"reconcile_every_ms":3000}
```

**数字：6 个样本全部 < 1.1 ms；中位 0.943 ms；最慢 1.012 ms。** 本机回环 + 1 ms 探针粒度，真实跨机还要加 RTT。

## 5. 场景 B：通知丢失，200 ms 版本轮询兜底

### 构造丢失（真实杀连接）

```bash
redis-cli -p 6390 CLIENT KILL TYPE pubsub
redis-cli -p 6390 PUBSUB CHANNELS
# 然后 update + 观察
./permctl stale -nodes 18091,18092 -grant manager:invoice:read \
  -sub u-alice -obj invoice -act read -expect true -duration 6s -interval 5ms
```

真实输出：

```text
$ redis-cli -p 6390 CLIENT KILL TYPE pubsub
2
$ redis-cli -p 6390 PUBSUB CHANNELS
（空）

--- node logs after CLIENT KILL ---
node=:18091 event=subscription_lost err="EOF" action=stop_resubscribe fallback=poll+reconcile
node=:18092 event=subscription_lost err="EOF" action=stop_resubscribe fallback=poll+reconcile
```

`go-redis` 自己还打了一行库日志，证明确实是连接层被杀：

```text
redis: 2026/12/10 11:28:02 pubsub.go:159: redis: discarding bad PubSub connection: EOF
```

这里刻意做了一件贴近真实故障的事：**收到 EOF 后停止重订阅**（`action=stop_resubscribe`），
而不是在循环里无限重连。否则 go-redis 会在毫秒内自动重订阅，`update` 很可能又送达，
就构造不出“通知真的丢了”。真实系统里订阅 goroutine 死掉、重连退避过长，都会落到这个状态。

### 陈旧窗口

```text
stale published_version=2 sub=u-alice obj=invoice act=read expect=true publish_epoch_ms=1796873282301
node=http://127.0.0.1:18091 stale_window_ms=168.595 first_correct_version=2 wrong_decisions=21 requests_after_publish=21
node=http://127.0.0.1:18092 stale_window_ms=79.413  first_correct_version=2 wrong_decisions=11 requests_after_publish=11
```

- 窗口内两节点仍是 v1，`u-alice invoice:read` 返回 `false`（本应 `true`）；
- 节点日志显示换快照来源是 `poll`，不是 notify：

```text
event=poll_version_newer local=1 remote=2
event=snapshot_applied source=poll version=2 old_version=1 rows_bytes=443 digest=738b87d5ab0e took_ms=0.936
```

- 陈旧窗口由 200 ms 轮询相位决定：**79.4 ms 和 168.6 ms 都小于 200 ms**；
- 以 5 ms 一次的 HTTP 请求统计，窗口内分别有 21 / 11 次“本应放行却拒绝”。

## 6. 场景 C：版本轮询关闭 + 订阅丢失，只等 3 s 对账

### 命令

```bash
./permctl seed
./permctl pdp -addr :18092 -redis 127.0.0.1:6390 -poll 0 -reconcile 3s
redis-cli -p 6390 CLIENT KILL TYPE pubsub
./permctl stale -nodes 18092 -grant employee:order:refund \
  -sub u-bob -obj order -act refund -expect true -duration 6s -interval 5ms
```

节点日志先确认两条快路径都没了：

```text
event=poll_disabled flag=-poll=0 fallback=notify+reconcile
event=subscription_lost err="EOF" action=stop_resubscribe fallback=poll+reconcile
```

### 真实输出

```text
$ redis-cli -p 6390 CLIENT KILL TYPE pubsub
1
$ redis-cli -p 6390 PUBSUB CHANNELS
（空）

stale published_version=2 sub=u-bob obj=order act=refund expect=true publish_epoch_ms=1796873286010
node=http://127.0.0.1:18092 stale_window_ms=2823.506 first_correct_version=2 wrong_decisions=523 requests_after_publish=523 last_wrong_version=1 last_wrong_allowed=false
```

对账日志（发布约 11:28:06.0，下一次 3 s tick 在 08.832 才换快照）：

```text
11:28:02.831383 event=snapshot_applied source=startup version=1
11:28:05.833312 event=reconcile_ok source=reconcile version=1 changed=false
11:28:08.832442 event=snapshot_applied source=reconcile version=2 old_version=1 took_ms=0.494
```

- 陈旧窗口 **2823.5 ms**：不是“固定 3000 ms”，而是“距离下一次 3 s tick 的时间”，相位决定，最坏接近 3 s；
- 5 ms 一次请求，窗口内 **523 次**“本应放行却拒绝”（`u-bob order:refund` 一直 `false`，version=1）；
- 收敛后立即变 `true`：

```text
$ curl -s "http://127.0.0.1:18092/authz?sub=u-bob&obj=order&act=refund"
{"allowed":true,"version":2,"sub":"u-bob","obj":"order","act":"refund","snapshot_age_ms":117,"latency_us":7}
```

## 7. 场景 D：坏快照保留旧版本 + 告警 + 修复

### 注入坏数据

```bash
./permctl update -bad-json
# 真实写入的 policy:rows 是半截 JSON：
# {"grants": {"manager": ["order:read"
```

```text
update version=2 action=bad_json rows="{\"grants\": {\"manager\": [\"order:read\""
```

### 两节点加载失败，但继续用 v1 服务

```text
node=:18091 event=snapshot_load_failed source=notify version=2 rows_bytes=36 \
  err="decode policy:rows: unexpected end of JSON input" action=keep_old_snapshot current_version=1
node=:18092 event=snapshot_load_failed source=notify version=2 rows_bytes=36 \
  err="decode policy:rows: unexpected end of JSON input" action=keep_old_snapshot current_version=1
```

坏版本发布后（`sleep 0.6` 再检查），两节点仍在服务，判定是**旧快照**（不是 503，也不是清空）：

```text
$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"
{"allowed":false,"version":1,...}
$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=order&act=read"
{"allowed":true,"version":1,...}       # 旧快照里 manager 有 order:read，继续放行
$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"
{"allowed":false,"version":1,...}

$ curl -s "http://127.0.0.1:18091/status"
{"node":":18091","version":1,"snapshot_age_ms":833,"digest":"e2065fd09cfd",...,"reload_fail":5,...}
```

- `reload_fail=5`：坏版本在约 0.6 s 内被通知、轮询、对账反复尝试了 5 次，全部失败；
- 日志按版本去重，只告警一次（否则 200 ms 轮询会刷屏）；
- **这是需要正文补一句的地方**：坏快照不是“失败一次就结束”，poll/reconcile 会持续重试，生产要限速/告警，别把重试打成风暴。

### 修复：从权威镜像重建 v3

```bash
./permctl update -rebuild -grant manager:invoice:read
```

```text
update version=3 action=rebuild_from_default,grant manager:invoice:read publish_epoch_ms=1796873289875
...
node=:18091 event=snapshot_applied source=notify version=3 old_version=1 ... took_ms=0.271
node=:18092 event=snapshot_applied source=notify version=3 old_version=1 ... took_ms=0.210
```

发布（09.875）到两节点生效（09.8759）约 **0.9 ms**。判定恢复：

```text
$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"
{"allowed":true,"version":3,...}
$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"
{"allowed":true,"version":3,...}
```

## 8. 和正文对得上 / 对不上

### 对得上

1. **「版本号 + 周期性全量对账」这个组合是有效的。** 通知只带版本号，节点本地比较版本；通知丢了有 200 ms 轮询；轮询也关掉还有 3 s 全量对账。三个场景分别打掉一条链路，剩下的都能收敛。
2. **「换快照必须旁路构建成功再原子替换」是必要的。** 场景 D 里坏 JSON 没把旧快照冲掉：构建失败 → 保留 v1 → 继续服务 → 告警。若原地 `LoadPolicy`/原地清空，就是正文说的“旧策略直接变无策略”。
3. **「判定只读内存」成立。** `/authz` 只读 `atomic.Value` 里的快照，handler 内 `latency_us` 2–13 µs（不含 curl 进程与网络）。
4. **「通知丢一条，某节点用旧策略」是真实可达的状态。** 但它的持续时间由兜底链路决定：有 200 ms 轮询就是 ≤200 ms，有 3 s 对账就是 ≤3 s，不是天然“永久”。

### 对不上 / 正文需要改口径

1. **参数数量级不同。** 正文写“每 30 秒拉一次版本号，每小时无条件全量对账”；本实验为了在几秒内看到结果，用的是 **200 ms / 3 s**。因此：
   - 场景 B 的 79.4 / 168.6 ms **不能**直接当成正文 30 s 参数下的陈旧窗口；
   - 若按正文 30 s，通知丢失后的最坏窗口应写成 **≤30 s（再加一次全量加载耗时）**，不是 168.6 ms；
   - 若按 1 h 对账，轮询也坏掉时最坏是 **≤1 h**，这才是“接近永久”的量级。
2. **「通知丢一条 → 某节点永久用旧策略」说得太满。** 只有“通知丢 + 版本轮询失效/关闭 + 对账也失效/关闭”才永久。本实验 C 里 poll=0 且订阅丢失，仍然在 2.85 s 被 3 s 对账救回来。正文可以改成“没有版本号/对账兜底时才会永久”。
3. **正文没写“坏快照会被反复重试”。** 实测一个坏版本在约 0.6 s 内触发 5 次失败加载（notify + 200 ms poll + 3 s reconcile）。生产实现需要按版本去重告警 + 退避，否则坏策略会变成重试风暴。
4. **通知里的版本号只用于“是否更新”，没有做严格 CAS。** 本实现是 `remote > local` 才加载；如果两个控制面并发发布、通知乱序，最终仍由“读最新 version+rows”收敛，但没有验证“拒绝旧版本通知”的显式逻辑。正文若要强调“校验版本号”，应补一句是单调比较还是 CAS。
5. **正文的 19.5 倍（3.6 µs vs 70.6 µs）是单机 casbin 判定 vs 本机 HTTP。** 本实验的 0.735–1.012 ms 是“发布 → 两节点都换完快照”的端到端时间，不是同一个指标，不能混用。

## 9. 未验证项（如实标注）

- **真实跨机网络**：全部在本机回环；同可用区还要加 0.3–1 ms RTT，跨地域更多。本文的 0.735–1.012 ms 是下界。
- **Redis 高可用**：没测主从切换、哨兵、Cluster、网络分区；没测 `CLIENT KILL` 之外的真实断网。
- **Redis Cluster 的 sharded Pub/Sub**：示例是单机 Pub/Sub。
- **大策略量**：只有 4 个角色、3 个用户、421–443 B 的 JSON；加载 0.2–1.0 ms。策略到几万行时，全量对账的成本和停顿没有测。
- **正文的 30 s / 1 h 原参数**：没有按原值跑；参数可配，但数字会变成“≤30 s / ≤1 h”。
- **多租户域（dom）**：示例是简化 RBAC（sub→role→perm），没有 casbin 的 `dom` 维度；正文的多租户结论没有在本例复验。
- **监控/告警对接**：只有 stdout 日志，没有接 Prometheus/告警通道。
- **多控制面并发写**：Lua 保证“版本 +1 与写 rows”原子，但没压测多个 update 并发、通知乱序。
- **进程崩溃/重启中的发布**：没测“发布到一半进程挂了”；Redis 关闭了落盘，重启即丢数据，靠 `seed` 重建。

## 10. 文件清单

| 文件 | 作用 |
|---|---|
| `main.go` | 单二进制：`seed` / `update` / `pdp` / `measure` / `stale` / `check` |
| `go.mod` / `go.sum` | `github.com/go-redis/redis/v8 v8.11.4` |
| `policy-seed.json` | 控制面的初始策略镜像（`seed` / `-rebuild` 读它；PDP 二进制不含策略） |
| `run.sh` | 一键从零跑 A/B/C/D，起停 Redis 与节点，输出汇总 |
| `out/` | 本次运行的原始输出（每场景命令输出、节点日志、summary） |
| `REPORT-dist.md` | 本文件 |

复跑后看 `out/summary.txt`；节点日志在 `out/*-node-*.log`。
