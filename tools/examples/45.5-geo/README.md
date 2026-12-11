# 45.5 地理空间检索：示例区

对应节：[45.5 地理空间检索（GeoHash / 空间索引）](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.5-地理空间检索.md)

这是一节“二维范围查询”的完整实验：一个原理版（不装任何组件就能跑），三个生产版（Redis GEO、Elasticsearch geo_point、PostGIS）。三套真实组件跑的是同一个问题——**“附近 3km”怎么查、边界在哪、哪里会静默出错**。

## 目录

```
code/            原理版：geohash 编码 / 9 格邻居 / 召回率 / 编码序≠距离序（仅标准库）
prod/redis/      生产版之一：Redis 8.10.2 的 GEO 命令族，八步
prod/es/         生产版之二：Elasticsearch 8.15.3 的 geo_point，距离 + 排序 + 三条失败路径
prod/pg/         生产版之三：PostGIS 3.4，GiST 索引、EXPLAIN 计划、单位坑（psql 跑，为了看计划）
out/             上面四份程序的原样输出（正文的每个数字都来自这里）
run.sh           起停三种组件 + 一条命令跑任一层
```

## 跑法

```bash
./run.sh up          # Redis(:6391) + 单节点 ES 8.15.3(:9241) + PostGIS 容器(:5546)
./run.sh principle   # 先跑这个：go run .，不需要任何外部服务
./run.sh redis       # Redis GEO 八步
./run.sh es          # ES geo_point 九步
./run.sh pg          # PostGIS（psql + EXPLAIN）
./run.sh down        # 全停（PostGIS 容器一并删）
```

前置：`go` 1.21+、`redis-server` 8.x、`docker`；ES 复用仓库里已有的 `.cache/es/elasticsearch-8.15.3`（45.2 / 45.3 已经下过，不用再下 430MB）。macOS 上 Redis 用 Homebrew 装的即可。

## 三层各自证明了什么

### 原理版 `code/`

| 输出段 | 结论 |
|---|---|
| 1. 位数与格子尺寸 | 北京纬度：20 位≈30km、25 位≈3.7km、30 位≈937m、52 位≈46cm |
| 2. 一个点怎么编出来 | 12 步逐位手算表，和 `wx4gd94yjn` 对得上 |
| 3. 相邻 9 格 | 贴边 1.70 米的两点前缀不同（`wx4g6x` / `wx4g6z`），9 个邻居前缀列出来 |
| 4. 9 格覆盖多大半径 | 实测拐点：`r ≤ 格子短边` 时 0% 漏，超过就开始漏（1.2 倍 0.7%，2 倍 17.1%） |
| 5. 召回率 | 25 位：1 格 49.5% / 9 格 100%；30 位（格子比半径细）：1 格 5.0% / 9 格 22.0% |
| 6. 编码序 vs 距离序 | 按 geohash 取前 5 个，最近的点排第二（967m 在 583m 前面） |

### 生产版之一 `prod/redis/`

`GEOADD / GEOPOS / GEOHASH / GEODIST / GEOSEARCH / ZRANGEBYSCORE` 全部真实回显，重点是三件 Redis 文档里不显眼的事：

1. **zset 里的 score 不是标准 geohash 整数**：Redis 用 `±85.05112878` 的纬度区间，同一个点算出来是 `4069887154388167`，标准编码是 `4068808852105427`——所以自己拼 score 区间去查，一定查不到。
2. **`GEOHASH` 的 11 位里最后一位恒为 `'0'`**（20 个点实测 20/20），只有前 10 位有信息；前 10 位里前 9 位与标准实现 20/20 一致。
3. **9 格问题 Redis 已经替你做了**：`GEOSEARCH 5m` 能召回 1.37 米外的贴边点；自己用 `ZRANGEBYSCORE` 只查中心格就漏，必须拼 9 段区间。

规模与删除：10 万点 = 8,507,057 字节（85 字节/点，1000 万点约 811MB）；`DEL` 10 万点 9.6–10.5ms，`UNLINK` 0.2–0.6ms（慢 16–48 倍）。

### 生产版之二 `prod/es/`

5000 个点、`geo_point` mapping：`geo_distance` 3km 命中 154、按 `_geo_distance` 排序带回米数；`geo_bounding_box` 同范围 288。三条失败路径：

- `"distance": 3`（不带单位）按 3 米算 → 0 命中；写 `"3km"` 才是 154。
- 自己存 geohash 字段做 `prefix` 查询 → 命中 5 个，**不含 2 米外的邻居点 B**；`geo_distance 10m` 才是 2 个。
- 坐标写成 `[纬度, 经度]`：国内的点直接 400（`illegal latitude value`）；纬度小于 90 的地区（伦敦）**201 静默写入**，之后按真实坐标查 100km 才能找到它。

### 生产版之三 `prod/pg/`

PostgreSQL 16.4 + PostGIS 3.4，5000 个点：

- 不建索引：`Seq Scan` 161 行 / 297ms；建 `GiST` 后 `Bitmap Index Scan` 161 行 / 4.3ms。
- 列用 `geometry` 而不是 `geography`，`ST_DWithin(..., 3000)` 就是 3000 **度** → 5000 行全命中。
- 用 `ST_Distance(...) < 3000` 过滤 → 索引完全用不上（`Seq Scan`）。
- `&&` 只是包围盒粗筛：同一矩形 `&&` 321 行，`ST_Covers` 251 行，圆 182 行。

## 哪些数字会漂

| 数字 | 性质 |
|---|---|
| 原理版的召回率 / 漏点率 | 固定随机种子，可完全复跑 |
| Redis 内存（85 字节/点） | 随 member 名长度轻微浮动；比值稳定 |
| Redis `DEL` / `UNLINK` 耗时 | 随机器负载漂（同一台机器两次差 3–5 倍），只看量级与比例 |
| Redis 写入 10 万点耗时 | 0.3–1.0 秒（单机、流水线 1000 条一批） |
| ES bulk 5000 条 | 0.5–1.2 秒（单节点、`refresh=true`） |
| PostGIS 执行时间 | 命中数稳定；耗时 200–300ms（Seq Scan）与 4.1–4.3ms（索引）之间漂，只比倍数 |
| PostGIS 的点集 | 用 `setseed(0.42)` 固定，两次跑命中数一致 |

## 明确未验证

1. **集群形态**：Redis 只跑了单机；`CLUSTER KEYSLOT` 跨槽、槽迁移时大 key 的实际影响没测（正文写成机制说明 + 字节数推算，标注为推算）。
2. **真实规模**：最多 10 万点；千万级下 `GEOSEARCH` 的 p99、PostGIS 百万行的索引膨胀没测。
3. **PostGIS 在 amd64 模拟层上跑**（Apple Silicon + `linux/amd64` 镜像），绝对耗时比原生慢，只用于量级对比。
4. **ES 单节点、`number_of_replicas:0`**：没覆盖副本、分片跨机时的空间查询行为。
5. **H3 / S2**：正文只作为“别的网格形状”提一句，没有实验。
6. **地图坐标系**：全部用 WGS84（GPS 原始坐标）；国内地图厂商的 GCJ-02 偏移不在本篇范围，正文点了一句“先转坐标系再入库”。
