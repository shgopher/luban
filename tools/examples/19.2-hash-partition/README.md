# 19.2 哈希分区：示例区

对应正文：[19.2 哈希分区](../../../v2/L1-分布式原理/19-数据分区/19.2-哈希分区.md)。

- `principle/main.go`：纯 Go 原理版，固定输入、无随机数、无时间；五笔账——取模落点、字符串 key 走 FNV、扩容迁移比例、翻倍迁移、预分桶粒度、FNV 后缀雪崩。
- `principle/crc16_check.go`：复刻 Redis 的 CRC16-CCITT + hash tag 槽位算法，验证手算槽位等于 `CLUSTER KEYSLOT` 回显（`go run crc16_check.go`）。
- `bench/hash_bench_test.go`：六种哈希/拼 key 的真实基准（`go test -bench=. -benchmem`）。
- `production/run.sh`：真实 Redis 7.4.1 Cluster（3 主、16384 槽）的槽位映射、hash tag、`CROSSSLOT` 报错与可退。
- `raw/`：本机与远程的原始回显。

## 跑法

```bash
cd principle && go vet ./... && go run . && go run crc16_check.go
cd ../bench && go test -bench=. -benchmem -run='^$' -benchtime=300ms
# 生产版（本机自建 cluster 或复用已有 cluster）：
bash production/run.sh "redis-cli -c -p 7000"
# 远程（无需新建容器，复用已健康的 3 主 cluster）：
bash production/run.sh "docker exec luban195-redis-7000 redis-cli -c -p 7000"
```

## 真实输出

原理版（本机 `go1.27.1 darwin/arm64` 与远程 `go1.24.5 linux/amd64` 逐字一致，见 `raw/local-principle.txt`、`raw/remote-principle.txt`）：

- 账 1：整数 key 1001–1007 的 `k%8` 是 1–7，扩到 9 片后 `k%9` 变成 2–8——同一批 key 整列改落点。
- 账 2：`N→N+1` 迁移比例 8→9 为 88.9%、1000→1001 为 99.9%，与理论 `N/(N+1)` 逐行相等。
- 账 3：`N→2N` 迁移比例恒为 50.0%。
- 账 4：9 分片下，16 桶每片 1–2 个偏离 12.5%，1024 桶每片 113–114 个偏离 0.2%。
- 账 5：`node-1#0`…`node-1#7` 的 FNV-1a `%16` 是 0/3/6/9/12/15/2/5，步长 3 的等差数列，不是随机散开。

CRC16 校验（`raw/local-crc16.txt`、`raw/remote-crc16.txt` 逐字一致）：

- `user:1001`：`CRC16=0x5650`，`0x5650 % 16384 = 5712`，Redis `CLUSTER KEYSLOT` 回显同为 5712。
- `user:{42}:name` 与 `user:{42}:age`：完整 key 的 CRC16 不同，但 Redis 只哈希 `{}` 内的 `42`，两者槽位都是 8000；`user:{43}:name` 是 3937。

基准（`raw/local-bench.txt` 本机 Apple M1 / `raw/remote-bench.txt` 远程 AMD EPYC 7K62，见「浮动说明」）：

- 本机：`CRC32 7.0ns`、`FNV-1a 7.7ns`、`maphash 3.9ns`、`SHA-1 47.5ns`、`MD5 101ns`、`fmt.Sprintf 52ns`（1 alloc）。
- 远程：`CRC32 29.7ns`、`FNV-1a 36.5ns`、`maphash 14.2ns`、`SHA-1 499ns`、`MD5 429ns`、`fmt.Sprintf 570ns`（1 alloc）。

生产版（远程 Redis 7.4.1，见 `raw/remote-production.txt`）：

- 集群健康 `cluster_state:ok`、`cluster_slots_assigned:16384`；`cluster_size` 观察期间从 3 变到 4（集群在扩节点），判据看槽位号与命令回显，不看节点数。
- 槽位：`user:1001→5712`、`user:1002→9779`、`order:1001→241`。
- hash tag：`user:{42}:name` 与 `user:{42}:age` 都落 8000，`MSET`/`MGET` 成功返回 `alice 30`。
- 失败路径 1：不用 hash tag 的 `MSET user:1001:name user:1002:age` 报 `CROSSSLOT Keys in request don't hash to the same slot`。
- 失败路径 2：多 key `DEL` 跨槽同样报 `CROSSSLOT`，改为逐个单 key `DEL` 成功（返回 1）。
- 失败路径 3：客户端不带 `-c` 连错节点 → `MOVED 5712 172.27.0.5:7003`，被指去持有该槽的节点。
- 扩容活证据：`CLUSTER NODES` 显示 7003 持有 `5461-6826`（含 5712），是从 7001 的整段里切出来的；key 的槽位始终是 5712，变的是槽→节点映射。
- 可退：只删本轮写入的 `luban192:k1`、`user:{42}:name`、`user:{42}:age`，`GET` 返回空，集群仍 `cluster_state:ok`、`PONG`；未改集群结构、未删非自有数据。

## 浮动说明

- 基准数字随 CPU/Go 版本大幅变化：本机 M1 与远程 EPYC 的 SHA-1 差一个数量级（47.5ns vs 499ns）。判据是「同一台机器内非加密哈希比加密哈希快一个数量级、maphash 不分配」这个相对关系，不是绝对纳秒值。正文只引用本机 M1 数字并注明机器。
- `maphash` 用随机种子，同一 key 重启进程后槽位会变——正文已写明「跨进程一致要换固定种子哈希」。
- 原理版无随机数、无时间、无 map 遍历，两端逐字一致；改输入就要重跑并同步正文数字。
- 生产版复用远程已健康的 3 主 cluster（未新建容器、未改槽位分配），`luban192:` 前缀只用于本轮演示并已删净。本机跑需自建等价 cluster。
- `CROSSSLOT` 回显文本随 Redis 版本略有差异，7.4.1 为 `Keys in request don't hash to the same slot`。
- `MOVED` 后面的节点 IP/端口（`172.27.0.5:7003`）随集群实际拓扑变化；判据是「槽号 5712 与持有者一致」，不是具体 IP。观察期间集群从 3 主扩到 4 主，5712 槽由 7001 迁到 7003，正好演示了扩容搬的是槽区间。
