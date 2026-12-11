# 45.3 示例：分片数、副本数、refresh 间隔的算术与真实测量

对应节：[45.3 搜索引擎架构：分片数、副本数、refresh 间隔](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.3-搜索引擎架构.md)

两层演示，原理层不依赖任何服务，生产层连真实 Elasticsearch 三节点集群：

| 层 | 目录 | 回答什么 |
|---|---|---|
| 原理层 | `code/` | 三个数字怎么用算术算出来：总量除出分片数、refresh 换算成每天的段数、副本换算成存储与容忍度 |
| 生产层 | `es/` | 真实 ES 8.15.3 集群上：分片落在哪、改分片数报什么错、1s 与 30s 的段与合并差多少、副本 0/1 的写与存储、1 与 12 分片的扇出、三条失败路径、节点挂掉后的真实表现 |

两层的接缝在「每文档字节」这个输入上：原理层把它当参数（表里给 99 / 512 / 1024 / 2048 四档），生产层第 2 步把它量出来（147 字节 JSON → 合并后 99 字节落盘）。原理层不猜这个数，只负责「给了这个数之后怎么算下去」。

## 跑法

```bash
# 原理层：Go，无外部依赖
cd code && go run .

# 生产层：起三节点 ES（首次会下载 425MB tar 包），再跑八步实验
cd ..
./run.sh up        # 起 node-a(9231) / node-b(9232) / node-c(9233)，已运行则复用
./run.sh demo      # 八步：环境 → 建索引看落点 → 每文档字节 → 分片数改不动 + reindex/别名
                   #       → refresh 1s vs 30s → 副本 0 vs 1 → 扇出 1 vs 12 → 失败路径与可退
./run.sh failover  # 停 node-c → 看分片/健康/查询/写入 → 重启 → 等副本自动补回
./run.sh quorum    # 再停 node-b/node-c，只剩 1/3 票 → 集群回 503、写入被拒 → 重启恢复
./run.sh down      # 停掉三个节点
```

`run.sh` 需要 `curl`、`go`、`tar`。ES 走官方 tar 包（`artifacts.elastic.co`），不依赖 Docker Hub；如果机器上已经跑过 45.2 的示例，会直接复用 `.cache/es/elasticsearch-8.15.3`，不重复下载。

## 目录

| 文件 | 内容 |
|---|---|
| `code/main.go` | 原理层：存储→分片数→扇出与归并候选→每天段数与合并遍数→副本表→每文档字节灵敏度 |
| `es/main.go` | 生产层公共部分：HTTP 封装、`_cat` 解析、bulk 灌数、`_stats/store`、`_nodes/stats/indices/merge`（URL 单数、字段复数）、failover 的 kill/down/recover/quorum 四种模式 |
| `es/demo.go` | 生产层八步实验本体 |
| `run.sh` | 起停三节点集群、安装（复用）发行版、按模式调 `es`、故障演练编排 |

## 环境

- Elasticsearch **8.15.3**（Lucene 9.11.1），官方 tar 包 `elasticsearch-8.15.3-darwin-aarch64.tar.gz`
- 三个节点同机不同端口（9231/9232/9233，transport 9331/9332/9333），每节点 **640MB** 堆，`node.roles: [master,data,ingest]`
- Go **1.27.1**，macOS Apple Silicon
- 宿主机磁盘水位线已关闭（`cluster.routing.allocation.disk.threshold_enabled: false`）——本机磁盘常年高水位，不关掉 ES 会拒绝分配分片、索引一直 red。**这条只在实验环境用，生产上要靠清磁盘，不是关水位线。**

## 真实输出（原理层）

```
$ cd code && go run .

输入：5 亿文档 × 512 字节/文档，写入 2000 条/秒，单分片目标 30 GiB

== 1. 存储与分片数：先算总量，再除出分片 ==
主存储 = 5e+08 × 512 B = 238.4 GiB；1 副本 → 总存储 476.8 GiB
按单分片 30 GiB 算，至少要 8 个主分片（向上取整）

分片数      单分片(GiB)       扇出       归并候选         段/天(1s)      判定
1        238.4          1        10           86400      单分片过大：恢复慢、合并重
4        59.6           4        40           345600     单分片过大：恢复慢、合并重
8        29.8           8        80           691200     合理
16       14.9           16       160          1382400    合理
32       7.5            32       320          2764800    合理
64       3.7            64       640          5529600    扇出过大：协调节点归并成本高

== 2. refresh 间隔：每天产生多少新段 ==
每次 refresh，每个分片最多把内存缓冲刷成 1 个新段；所以段数上界 = 刷新次数 × 分片数
refresh    刷新/天         新段/天(8 分片)     合并遍数         写完多久能搜到
1s         86400        691200         4.8          1 秒
5s         17280        138240         4.1          5 秒
30s        2880         23040          3.4          30 秒
60s        1440         11520          3.1          60 秒

== 3. 副本数：买的是读能力与故障容忍，不是写入能力 ==
副本数        存储倍数         可承接查询          容忍挂机         代价
0          1x           1x             0 台          节点一挂就读不到这一份
1          2x           2x             1 台          多 1 份存储 + 同步写开销
2          3x           3x             2 台          多 2 份存储 + 同步写开销

== 4. 灵敏度：每文档字节是最大的杠杆 ==
字节/文档            主存储(GiB)       建议分片         备注
99 B             46.1           2            本机实测（147 字节 JSON 合并后 99 字节）
512 B            238.4          8            假设值
1024 B           476.8          16           假设值
2048 B           953.7          32           假设值
```

## 真实输出（生产层，八步摘要）

```
$ ./run.sh demo

== 0. 环境：三个节点、各自数据目录 ==
Elasticsearch 8.15.3（Lucene 9.11.1，default），集群 health=green，节点数=3

== 1. 建索引 shop_v1：3 主分片 × 1 副本，refresh 1s ==
读回 settings：number_of_shards=3 number_of_replicas=1 refresh_interval=1s
shard   pri/rep  state      node
0       r        STARTED    node-c
0       p        STARTED    node-b
1       p        STARTED    node-c
1       r        STARTED    node-a
2       p        STARTED    node-a
2       r        STARTED    node-b

== 2. 灌 60000 条，量出「每文档真实占多少字节」 ==
原始 JSON 一条约 147 字节（title+body+6 个字段，中文按 UTF-8 3 字节算）
写入 60000 条耗时 14.41s（4164 条/秒，1000 条一批，refresh 1s）
合并前：shop_v1  pri=3 rep=1 docs=60000 store=13mb pri.store=6.5mb，段 55 个，每文档主存储 114 字节
强制合并成 1 段后：段 6 个，每文档主存储 99 字节（0.10 KB）

== 3. 想从 3 分片改成 6 分片：改不动 ==
PUT /shop_v1/_settings number_of_shards=6 → HTTP 400
  illegal_argument_exception: Can't update non dynamic settings [[index.number_of_shards]] ...
_reindex shop_v1 → shop_v2（6 分片）：created=60000 took=15225ms 墙钟=15.37s
别名 shop → shop_v2；应用只认别名，切换是原子的（一次请求，不是两条命令）

== 4. refresh 1s vs 30s：可见性、段数量、合并次数、写入耗时 ==
refresh  写入耗时      段(写完)   段(8s后)   合并次数    合并耗时    主存储
1s       25.46s      16        16         12         3455ms     5.1 MB
30s      19.183s      6         6          0          0ms        4.8 MB
refresh_interval=-1 时：写完立刻 GET /vis/_count → 0 条
带 ?refresh=true 再写一条：GET /vis/_count → 2 条

== 5. 副本 0 vs 1：写入没变快，存储翻了一倍 ==
replicas=0：写入 12000 条 1.06s（11316 条/秒） 主存储 1.3 MB / 含副本 1.3 MB（1.00 倍）
replicas=1：写入 12000 条 1.503s（7982 条/秒） 主存储 1.4 MB / 含副本 3.0 MB（2.05 倍）

== 6. 扇出：同样 40000 条，1 分片 vs 12 分片 ==
索引       第1轮 term p50/p90/墙钟      第1轮 聚合 p50/p90/墙钟        第2轮 term                 第2轮 聚合
fan1     2/6/6.8                  2/3/4.8                  1/2/4.0                  2/3/4.0
fan12    13/35/25.6               16/34/29.0               11/28/20.2               16/26/20.9

== 7. 三条真实失败路径 ==
失败 1 深分页 from=10000 → HTTP 400
  illegal_argument_exception: Result window is too large, from + size must be less than or equal to: [10000] ...
失败 2 replicas=3 但只有 3 个数据节点（每分片最多 3 份）→ health=yellow 主 3 / 副本 9 / 未分配 3
  shard=0 prirep=r state=UNASSIGNED node=-
  shard=1 prirep=r state=UNASSIGNED node=-
  shard=2 prirep=r state=UNASSIGNED node=-
改回 replicas=1 → health=green

== 8. 可退：refresh 在线改、别名回滚 ==
PUT /ref_1s/_settings refresh_interval=30s → HTTP 200（dynamic，不用重建索引）
回滚后：alias=shop → index=shop_v1（60000 条）
```

## 真实输出（故障演练）

```
$ ./run.sh failover

停之前：health=green nodes=3
shop_v1 分片：主 3 / 副本 3 / 未分配 0
停之前：一次搜索命中 27500 条
停之后：health=red nodes=2
  shard=0 prirep=p state=STARTED   node=node-b
  shard=0 prirep=r state=UNASSIGNED node=-
  shard=1 prirep=p state=STARTED   node=node-a      ← 原主在 node-c，node-a 上的副本被提升
  shard=1 prirep=r state=UNASSIGNED node=-
  shard=2 prirep=p state=STARTED   node=node-a
  shard=2 prirep=r state=STARTED   node=node-b
停之后：有副本的 shop_v1，同一条搜索 HTTP 200，命中 27500 条
索引         health   pri/rep  docs
fan1       green    1/0      40000
fan12      red      12/0     26675
rep0       red      3/0      8065
shop_v1    yellow   3/1      60000
停之后：副本=0 的 fan12，HTTP 200，_shards total=12 successful=8 failed=4，命中 26675 条
停之后：不带 routing 写一条 → HTTP 201
...
第 14 次检查：health=yellow nodes=3 主 3 / 副本 3 / 未分配 2
第 17 次检查：health=green nodes=3 主 3 / 副本 3 / 未分配 0

$ ./run.sh quorum

第 1 次检查：health=unavailable(HTTP 503) nodes=-1 master_not_discovered_exception
第 3 次检查：health=unavailable(HTTP 503) nodes=-1 master_not_discovered_exception
此时搜索：HTTP 200，命中 39964 条，_shards total=3 successful=2 failed=1
此时写入：HTTP 503 cluster_block_exception: blocked by: [SERVICE_UNAVAILABLE/2/no master];
```

## 哪些数字会漂

- **不会漂**：`settings` 读回值、`_cat/shards` 的落点结构（哪台机器放哪一份由分配规则决定，具体组合每次建索引可能不同）、深分页的报错文本、`_reindex` 的 `created` 条数、原理层全部输出。
- **会漂（每次运行）**：写入耗时与吞吐（14.41s / 4164 条/秒 这类数字受本机负载影响，重跑常见 ±30%）、段数（合并线程随时在跑，同一索引两次读到的段数不同，实测见过 `48 → 12` 与 `16 → 16`）、合并次数与耗时、`_stats/store` 的字节数、`took` 与其 p50/p90。
- **会漂（结构上）**：`health` 的具体颜色取决于一起跑的其他索引。本示例里 `fan12`/`rep0`/`vis` 是副本 0 的索引，它们会把集群整体拖成 `red`，而 `shop_v1` 自己只是 `yellow`——这不是错，正文第「副本数与故障域」一节就是拿它当证据。
- **换版本会漂**：Lucene 的合并策略、段格式、`_cat` 输出字段名在大版本间变过（例如节点统计里 URL 是 `merge`（单数）、JSON 字段是 `merges`（复数））。

## 明确未验证的

1. **真实规模**：本示例最多 6 万条/索引、单机三进程。上亿文档下单分片 30GB 的恢复时间、段合并对 `iowait` 的实际影响，没有实测；正文里这些数字都写成「经验区间 / 上界估计」，没有冒充实测。
2. **跨机网络**：三个节点跑在同一台机器上，扇出的网络往返几乎为零。真实集群分片分散在多台机器，扇出开销会比本示例更大。
3. **副本重建时长**：`recover` 只证明「red → yellow → green」这个过程存在（本机约 30 秒），百 GB 级分片的副本重建要多久没测。
4. **云托管产品**：AWS OpenSearch / 阿里云 Elasticsearch 的分配策略、`refresh_interval` 默认值可能与自建不同（部分托管产品会关掉某些 `_cat` 接口或强制 `replicas ≥ 1`），未验证。
5. **`search_after` / `scroll`**：正文只说明它们是深分页的替代方案，本示例没有跑它们的对比实验。
