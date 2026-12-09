# 48.1-config-center：真实 etcd 下的发布、灰度、回滚、断线重连与启动兜底

[48.1 配置中心](../../../v2/L4-组件与技术/48-配置与协调/48.1-配置中心.md) 的生产版配套代码。

原理版（正文“成本账本”）算的是账：轮询和 watch 差多少延迟、坏配置的爆炸半径有多大、回滚慢一分钟损失多少。这一版换成真实组件：**内嵌启动一个真实的 etcd 3.5.17 单节点**（真 Raft、真 MVCC、真 watch 流，不是内存 map 模拟），用真实事务写版本、真实 watch 推变更、真实 `Compact` 制造历史压缩，回答六个问题：

1. 发布一版配置，canary 组先吃到、stable 组不动，延迟是多少？
2. 坏配置只打到 1/3 实例，回滚是几个毫秒还是二十分钟？
3. 发布工具绕过服务端校验，客户端还能不能兜住？
4. etcd 重启时 watch 断流，客户端怎么续、会不会漏事件？
5. 历史被压缩后，拿着旧 revision 的客户端怎么追上（`ErrCompacted`）？
6. 配置中心全挂，新实例只靠本地快照能不能起来？快照过期多久该告警？

## 跑法

需要 Go 1.24+（本机实测 Go 1.27.1）、能访问 Go module 代理。端口 `12379`（客户端）和 `12380`（peer）必须空闲；数据目录是临时目录，跑完自动清理。

```bash
cd tools/examples/48.1-config-center
go run .
```

只跑校验函数的单测：

```bash
go test -v ./...
```

第一次运行要下载 etcd 依赖（几百 MB 的模块缓存）；二进制本身不落地，etcd 是 `embed` 进进程的。

> ⚠️ 示例为了在笔记本上跑得快，开了 `cfg.UnsafeNoFsync = true`（关闭 etcd 的磁盘 fsync，不把数据强制刷盘）。生产 etcd 绝不能关：掉电会丢已确认的写。

## 七个场景与真实输出（macOS / Apple M1 / Go 1.27.1 / etcd 3.5.17）

完整原始输出见 [`raw.txt`](raw.txt)。下面的毫秒数会随机器浮动；**顺序和结论稳定**。etcd 的启动、重启耗时波动最大（0.3s–7s 都见过）。`raw.txt` 是 2026-12-09 的一次运行；之后只把重连退避的上限从约 2.5s 收到 2s，日志里没有走到这一段。

### 场景 0：真实 etcd 启动，三台实例从 etcd 拉到 v1

```text
=== 场景 0：真实 etcd 启动，写入 v1 ===
[   289ms] etcd 3.5.17（内嵌单节点，真实 Raft + MVCC + watch 流）监听 127.0.0.1:12379
[   292ms] v1 已写入 canary 与 stable 两个组（内容相同，各自有独立版本号）
[   293ms] [instance-a] 应用 v000001：timeout=500ms retry=2 feature=false
[   294ms] [instance-a] 启动：无快照，从 etcd 拉到 v000001
[   294ms] [instance-b] 应用 v000001：timeout=500ms retry=2 feature=false
[   294ms] [instance-b] 启动：无快照，从 etcd 拉到 v000001
[   295ms] [instance-c] 应用 v000001：timeout=500ms retry=2 feature=false
[   295ms] [instance-c] 启动：无快照，从 etcd 拉到 v000001
```

### 场景 1：发布 v2，先只推 canary

```text
[   597ms] 发布前        instance-a(canary) 当前 v000001（已应用，timeout=500ms retry=2）
[   597ms] 发布前        instance-b(stable) 当前 v000001（已应用，timeout=500ms retry=2）
[   597ms] 发布前        instance-c(stable) 当前 v000001（已应用，timeout=500ms retry=2）
[   598ms] [instance-a] 应用 v000002：timeout=800ms retry=2 feature=true
[   604ms] canary 收到 v2：发布到应用耗时 7ms（含 etcd 事务与 watch 推送）
[   805ms] 只推 canary 后 instance-a(canary) 当前 v000002（已应用，timeout=800ms retry=2）
[   805ms] 只推 canary 后 instance-b(stable) 当前 v000001（已应用，timeout=500ms retry=2）
[   805ms] 只推 canary 后 instance-c(stable) 当前 v000001（已应用，timeout=500ms retry=2）
[   806ms] [instance-c] 应用 v000002：timeout=800ms retry=2 feature=true
[   806ms] [instance-b] 应用 v000002：timeout=800ms retry=2 feature=true
[   812ms] stable 两台收到 v2：耗时 7ms；全量生效
```

### 场景 2：坏配置只打到 1 台，回滚 6ms

```text
[   812ms] 模拟监控：canary 的 P99 从 180ms 涨到 2.3s（示例里把 40 秒压缩成 0.8 秒）
[   813ms] [instance-a] 应用 v000003：timeout=5000ms retry=5 feature=true
[  1621ms] 告警确认：v3 的 5 次重试把下游流量放大；只有 1 台吃到，爆炸半径 = 1 台 × 40 秒
[  1623ms] [instance-a] 应用 v000002：timeout=800ms retry=2 feature=true
[  1629ms] 回滚完成：从告警到恢复 6ms；stable 两台全程没动过
```

### 场景 3：发布工具绕过服务端校验，客户端拒绝落地

```text
[  1634ms] [instance-a] 拒绝应用 v000004：timeout_ms=0 必须大于 0；继续用 v000002，上报 config_rejected_total=1
[  2029ms] 非法配置推送后    instance-a(canary) 当前 v000002（已应用，timeout=800ms retry=2）
[  2029ms] 非法配置推送后    instance-b(stable) 当前 v000002（已应用，timeout=800ms retry=2）
[  2029ms] 非法配置推送后    instance-c(stable) 当前 v000002（已应用，timeout=800ms retry=2）
[  2047ms] [instance-a] 当前已是 v000002，无需重复应用
[  2348ms] current 指针已回滚到 v2；instance-a 的配置从未被 v4 覆盖
```

### 场景 4：etcd 重启 + 连接被重置，退避 + 抖动重连

```text
[  3687ms] etcd 已停止：三台实例的 watch 流断开
[  6580ms] etcd 已重启：实例 a 的 watch 由 clientv3 内部自动续上，期间没有丢事件
[  6596ms] 把实例 b 的底层连接换掉（模拟中间设备 RST / 凭证轮换），逼出外层重连
[  6596ms] [instance-b] watch 中断：watch 通道关闭；74ms 后重连（退避 80ms + 抖动 -5ms）
[  7301ms] [instance-a] 应用 v000005：timeout=900ms retry=3 feature=true
[  7301ms] [instance-b] 应用 v000003：timeout=900ms retry=3 feature=true
[  7301ms] [instance-c] 应用 v000003：timeout=900ms retry=3 feature=true
[  7307ms] v5 推送成功：9ms；重连没有产生额外事件，也没有漏掉这次发布
```

### 场景 5：历史被压缩，`ErrCompacted` → LIST → 续 watch

```text
[  7308ms] 已压缩到 revision 11：更早的 watch 起点会返回 ErrCompacted
[  7308ms] [instance-d] 启动：读到本地快照 v000002（应用时间 08:08:23）
[  7308ms] [instance-d] 断线恢复：跳过启动 LIST，从快照 revision 6 直接续 watch
[  7318ms] [instance-d] watch 起点已被压缩（ErrCompacted），改走 LIST：重新拉全量后从新 revision 续 watch
[  7319ms] [instance-d] 应用 v000005：timeout=900ms retry=3 feature=true
[  8510ms] 压缩后重连      instance-d(canary) 当前 v000005（已应用，timeout=900ms retry=3）
```

### 场景 6：配置中心全挂，靠 26 小时前的快照降级启动

```text
[  9398ms] [instance-e] 启动：读到本地快照 v000005（应用时间 06:18:25）
[ 10900ms] [instance-e] 降级启动：配置中心不可用（context deadline exceeded），用快照 v000005 继续服务，已陈旧 26h0m2s；高优告警 config_stale=1（26h0m2s > 容忍窗口 24h0m0s）
[ 11201ms] 降级启动后      instance-e(canary) 当前 v000005（已应用，timeout=900ms retry=3）
```

## 代码怎么读

| 文件 | 作用 |
|---|---|
| `server.go` | 用 `embed` 启动真实 etcd 单节点（客户端 12379 / peer 12380），支持停止与同目录重启 |
| `store.go` | 发布（服务端校验 + CAS 事务 + 只增版本号）、强制发布（模拟绕过校验）、回滚指针、历史审计 |
| `agent.go` | 读快照、启动对齐、watch 循环、`ErrCompacted` 处理、退避 + 抖动重连、客户端二次校验、原子写快照 |
| `main.go` | 七个场景的编排与计时 |
| `raw.txt` | 一次完整运行的真实原始输出 |

四个关键设计，正文都有对应说明：

1. **版本号只增不减**：`seq` 计数器与 `current` 指针分开；回滚只移动指针。第一版代码把 `current` 的值 +1 当版本号，回滚后再发布就会覆盖历史版本，示例已改成独立计数器。
2. **发布用事务**：同时比较 `current` 与 `seq` 的 `ModRevision`，任一被改就重试，避免两个发布者互相覆盖。
3. **快照原子替换**：写临时文件再 `rename`，进程崩在写一半也不会读到坏快照。
4. **两层校验**：服务端拒绝非法配置；客户端应用前再校验一次，防止有人绕过发布 API 直接写 etcd。

## 可抄 / 可验 / 可退

```bash
# 可验：跑完整场景（会打印每个实例的应用版本与耗时）
go run .

# 可验：只跑校验单测
go test -v ./...

# 可退：把 current 指针切回上一个版本（等价于示例里的 Rollback）
# 需要 etcdctl，且端点与本示例一致时：
etcdctl --endpoints=127.0.0.1:12379 put /cfg/order-service/prod/canary/current 000002
```

示例里的回滚是 `Store.Rollback` 调用同一个事务；`etcdctl put` 是它的运维等价物。两者都只动指针，不重写版本内容。

## 没覆盖什么

- **多节点与故障切换**：真实 etcd 集群要 3/5 节点、TLS、认证、配额；示例是单节点 + 关 fsync，只用于把协议与失败路径跑通。
- **Nacos / Apollo 的协议差异**：它们的 watch 是长轮询 / UDP 推送，`ErrCompacted` 换成它们的失败语义（如 Nacos 的 304、Apollo 的 release key）。
- **网络分区 / 时钟**：示例用“停进程 + 换连接”模拟，不覆盖半连接、脑裂、跨机房延迟。
- **大配置**：etcd 默认单 key 1.5 MB 上限；证书、模型、词表应放对象存储，配置中心只存引用。
