# 44.5 读写放大与空间放大：可复跑示例

对应正文：[44.5 存储引擎：读写放大与空间放大](../../../v2/L4-组件与技术/44-数据库/44.5-读写放大与空间放大.md)。

目录里只有脚本、Go 源码和文本回显；数据库目录由程序现场建，不入库。

## 环境

- 生产版：远程 Ubuntu 24.04.1，Linux 6.8.0-48-generic，Go 1.24.5，Pebble v1.1.5，1 核 / 1.9 GiB。
- 原理版：任意装了 Go 的机器，不依赖任何服务。
- Pebble 是 CockroachDB 用的 RocksDB 家族 LSM 引擎，`db.Metrics()` 是它自己记的真实计数，等价于 RocksDB stats。

## 原理版（不依赖任何服务）

```bash
cd principle
go run main.go          # 真实回显见 raw/principle-output.txt
```

用 1000 条、每条 100 B 的手算数据，把 WA / RA / SA 化成数数：
- WA：fanout=2 要写 5 遍（5.00×），fanout=10 只写 2 遍（2.00×）；
- RA：L=4 层点查 1000 次，无布隆 4000 次读块，布隆误判率 1% 时降到 40 次；
- SA：覆盖写 3 遍是 4.00×，再删 200 个 key（留墓碑）升到 5.05×。

## 生产版（Linux 上跑）

```bash
cd production
go mod download         # 首次拉依赖；本机已有缓存可跳过
bash run.sh             # 真实回显见 raw/production-pebble.txt
```

`main.go` 依次做七件事：
1. 关掉压缩、每层挂 10 bit/key 的布隆过滤器，写 5 万条再覆盖写三遍；
2. 读 `db.Metrics()` 算写放大（BytesFlushed + BytesCompacted）；
3. 读 `ReadAmp()` 和各层文件数看读放大；
4. 点查 5000 个「落在键范围内但不存在」的 key，看 `Filter.Hits/Misses`；
5. 用 `DiskSpaceUsage()` / 逻辑数据算空间放大；
6. 全量合并后再量 SA（此时新旧文件并存，SA 会先升）；关闭重开让旧文件清理，SA 回落到约 1×；顺带验证重开后点读成功；
7. 失败路径：两个进程同时打开同一目录，第二个报 `lock held by current process`。

## 原始回显索引

| 文件 | 内容 |
|---|---|
| `raw/env.txt` | 机器与版本信息、运行命令 |
| `raw/principle-output.txt` | 原理版手算：WA 5.00×/2.00×、RA 4000→40、SA 4.00×/5.05× |
| `raw/production-pebble.txt` | 生产版全部回显：WA 2.61×、ReadAmp 2、布隆 4979/21、SA 1.25×→1.44×→1.04×、锁冲突报错 |

## 浮动说明

- 生产版数字是这台 1 核小机器的单次实测：compaction 触发时机、线程调度会让它每次略有不同（WA 在 2.3–2.6× 之间实测过）。结论只看量级与方向，不把某一位小数当承诺。
- `WriteAmp` 的引擎口径是 `(BytesFlushed + BytesCompacted) / BytesIn`；正文里另给了「物理写 / 逻辑写」的直观口径，两者都贴出来了，别混用。
- 布隆命中率取决于查询的 key 分布：这里特意选「落在 SST 键范围内但不存在」的 key，才能逼出过滤器判断；如果换成排在全部 key 之前的前缀，按键范围就能排除整个文件，过滤器计数会是 0——那不是布隆没用，是没轮到它出手。
- SA 在合并过程中会先升后降：新 SST 写好、旧 SST 尚未删除时两者并存；关闭重开（或后台清理）后旧文件回收，SA 回落到约 1×。这是真实行为，不是笔误。
- 原理版里「布隆误判率 1%」是典型的量级假设，不是实测值；它用来说明「省多少」的算法，真实误判率取决于 bit/key 和哈希次数。
