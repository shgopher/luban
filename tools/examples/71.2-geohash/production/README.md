# 71.2 生产版：Redis 8.10.2 上的「附近」

对应正文「生产版：Docker 里用 Redis 8.10.2 跑同一个「附近」」与「可退：影子索引 + RENAME」两节。

## 跑法

```bash
cd tools/examples/71.2-geohash/production
sh verify.sh      # 起容器、灌 10 万点、存储形态、可验两条、四条失败路径
sh verify2.sh     # 可退：影子索引 + RENAME 切换与回滚、单 key 覆盖、跨 180°、普通 zset
```

容器名 `luban712-redis`、端口 16394、`--save '' --appendonly no`（关持久化，避免把实验数据留在盘上）。镜像 `redis:8.10.2` 已在远端镜像库里，无需 pull。原始回显见 `raw/redis-verify-1.txt`（567 行）、`raw/redis-verify-2.txt`（131 行）、`raw/redis-plain-zset.txt`（14 行）。

## 实测到的数（远程 Ubuntu 24.04.1 / 内核 6.8.0-48 / 1 核 2G / Docker 29.10.2）

| 项 | 结果 |
|---|---|
| 灌入 | `--pipe` 100 001 replies、errors 0（10 万合成点 + 1 个北京中心点） |
| 存储形态 | `ZRANGE ... WITHSCORES` 分数如 4069885348993720（52 位整数）；`MEMORY USAGE` 7 756 275 B → **77.6 B/member** |
| 可验①：查询 | `GEOSEARCH ... BYRADIUS 1 km` 返回 440 条，Top5 距离 0.0002 / 0.0349 / 0.0436 / 0.0478 / 0.0661 km |
| 可验②：有损 | `GEOPOS` 往返误差：经向 5.9e-7°–1.9e-6°（约 5–16 cm）、纬向 1.2e-7°（约 1.4 cm） |
| 失败路径①经纬度写反 | `GEOADD geo:swapped 39.9042 116.4074` → `ERR invalid longitude,latitude pair 39.904200,116.407400` |
| 失败路径①纬度越界 | `GEOADD geo:live 116.4 91` → `ERR invalid longitude,latitude pair 116.400000,91.000000`（上限是 ±85，不是 ±90） |
| 失败路径②字符串键 | `GEOSEARCH str:key ...` → `WRONGTYPE Operation against a key holding the wrong kind of value` |
| 失败路径③普通 zset | `ZADD z:plain 0 a 1 b 2 c` 后 `GEOSEARCH` **静默返回空**（分数 0/1/2 换算是南纬 85° 附近） |
| 失败路径④参数 | 缺 `BY*` → `ERR wrong number of arguments`；`BYRADIUS abc km` → `ERR need numeric radius`；`BYRADIUS` 写在 `FROMLONLAT` 前**不报错**（8.10.2 顺序宽松） |
| 可退 | `RENAME geo:shadow geo:live` 后 `ZCARD` 100001→100000、`u0` 消失；回滚 `RENAME` 回来后 `ZSCORE u0` 恢复、`ZCARD`=100001；`RENAME geo:nope geo:live` → `ERR no such key` |
| 跨 180° | `w_east 0.0003` / `w_west 1.0639` km：球面距离跨经线仍算对 |
| 大半径 | 5 000 km 的 `GEOSEARCH` 返回 100 001 行（半径足够大时等于全表） |

## 边界

- 绝对延迟不可用：这台共享机当时 `load average` 20+，正文里的耗时数字一律引 macOS M1 的实测（`f = 98.1 ns/候选`），不引这里的数。
- 全量「10 万点 × 四结构」对比未在远端复跑（同一台 1 核机跑不动三外部库的构建），A/召回以 macOS 原始回显为准，原理版另在远端独立验证了 9 格 92.65% / 25 格 100%。
- 实验结束后容器与 `/root/luban712` 已删，不留数据。
