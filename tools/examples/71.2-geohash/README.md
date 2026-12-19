# 71.2-geohash：GeoHash 与空间索引

[71.2 GeoHash 与空间索引](../../../v2/L4-组件与技术/71-地理位置服务/71.2-GeoHash与空间索引.md) 的配套代码。

| 目录 | 是什么 | 跑法 |
|---|---|---|
| `principle/` | 原理版：stdlib-only 的 240 行 Go，`encode` 把经纬度压成一维前缀、`query` 查 (2k+1)² 格，自带造数、暴力真值、召回统计 | `cd principle && GO111MODULE=off go run main.go` |
| `production/` | 生产版：真实 Redis 8.10.2（Docker）灌 10 万点，验存储形态、坐标有损、四条失败路径、影子索引 + RENAME 可退 | `cd production && sh verify.sh && sh verify2.sh` |
| `code/` | 早期多结构对比程序（GeoHash / S2 / H3 / R 树 / 均匀网格），依赖 `h3-go`、`golang/geo`、`go-redis` | `cd code && go mod download && go run .` |
| `raw/` | `code/` 的原始回显（a–f）+ `principle-linux.txt` | — |

## 原理版回显（远程 Ubuntu 24.04.1 / Docker `golang:1.27.1-bookworm`）

```
原理版数据：n=20000（2 万点，20 个城市团）；p=6 的格子在北京 938 m × 611 m
北京 (39.9042,116.4074) 前缀：p=5 "wx4g0"，p=6 "wx4g0b"，p=7 "wx4g0bm"
查法                              格数       A        召回     候选/查询     结果/查询
强制 9 格(k=1)                    9.0    1.61    92.65%     110.7      68.7
强制 25 格(k=2)                  25.0    3.75   100.00%     257.8      68.7
自适应 k=ceil(r/c_min)           25.0    3.75   100.00%     257.8      68.7
```

手算样例（查询点北京城中心、r=1 km、真值 74）：9 格给 124 条候选、命中 72（漏 2）；25 格给 388 条、命中 74。

## 生产版

见 [`production/README.md`](production/README.md)。要点：`MEMORY USAGE` 7 756 275 B / 100 001 members = **77.6 B/member**；`GEOSEARCH` r=1 km 返回 440 条；`GEOPOS` 往返误差经向 5–16 cm、纬向 1.4 cm；写错经纬度、字符串键、普通 zset、缺 `BY*` 四条失败路径各有真实报错或静默空；`RENAME geo:shadow geo:live` 后 `ZCARD` 100001→100000 且可回滚。
