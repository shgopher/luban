# 63.2 召回 / 排序 / 重排 示例

对应章节：[63.2 召回 / 排序 / 重排](../../../v2/L4-组件与技术/63-推荐系统/63.2-召回-排序-重排.md)。

## 目录

| 路径 | 内容 |
|---|---|
| `principle/main.go` | 原理版：三路召回 → RRF(k=60) 融合 → top10 → MMR（λ=1.0 / 0.7 / 0.5），再附一个线性打分小实验。只依赖 Go 标准库，不依赖任何组件 |
| `prod/main.go` | 生产版：Go 服务通过 HTTP 调 Qdrant v1.12.5，做两路向量召回（命名向量 `collab` / `semantic`）+ `hot_score` 字段排序召回，在 Go 里算 RRF(k=60) 与 MMR，并调用 Qdrant 内置 `fusion=rrf` 对拍 |
| `data/points_v1.json` | Qdrant collection `items_v1` 的 11 个点（`i1`–`i11`，两个 2 维命名向量 + `category` / `hot_score` payload） |
| `data/points_v2.json` | Qdrant collection `items_v2` 的 12 个点（`i11` 的 `hot_score` 提到 200，并新增 `i12`） |
| `raw/principle-raw.txt` | 原理版真实输出（含 `go version go1.27.1 linux/amd64`） |
| `raw/prod-raw.txt` | 生产版正常路径真实输出（别名指向 `items_v1`） |
| `raw/fail-raw.txt` | Qdrant HTTP 4 条失败路径真实回显（400 / 404 原文） |
| `raw/fail-missing.txt` | 生产版以 `COLLECTION=items_missing` 运行时的真实报错与退出码 1 |
| `raw/builtin-rrf.txt` | Qdrant 内置 `fusion=rrf` 对拍：默认与传 `"k":60` 两次返回 |
| `raw/alias-rollback.txt` | 别名 `items_current` 从 `items_v1` 切到 `items_v2` 再回滚 `items_v1` 的 `-brief` 输出 |
| `run.sh` | 一条龙复跑脚本（Docker + curl + python3） |
| `teardown.sh` | 删除 `luban632-qdrant` 容器、`/tmp/luban632-qdrant-storage` 与 `.bin/` |

## 真实环境

- 主机：远程 Ubuntu 24.04.1 LTS，Docker 29.10.2（build 57d3ebd）
- 原理版：`golang:1.27.1-bookworm`，容器内 `go version` 为 `go1.27.1 linux/amd64`，`--network none` 不联网
- 生产版：`qdrant/qdrant:v1.12.5`（`-p 127.0.0.1:6333:6333`）；Go 服务只依赖标准库，用 Go 1.27.1 编译成 `linux/amd64` 静态二进制后在 `golang:1.27.1-bookworm` 容器里运行（本次远程主机当时被其他任务占满 CPU，编译在开发机上用同版本 Go 完成，运行在远程容器内）
- 实测脚本地址：`QDRANT_URL=http://127.0.0.1:6333`，`COLLECTION=items_current`

## 跑法

直接一条龙（会先编译两个 Go 程序，再起 Qdrant、建两个 collection 一个无索引 collection、采集所有 raw）：

```bash
bash run.sh
# 用完清理
bash teardown.sh
```

单独跑两层：

```bash
# 原理版（不需要任何组件，不联网也能跑）
cd principle && go vet ./... && go run .

# 生产版（先按 run.sh 起好 Qdrant 并建好 collection / 别名）
cd prod && go vet ./... && QDRANT_URL=http://127.0.0.1:6333 COLLECTION=items_current go run .
# 简写输出（热门列表 + top10，用于看别名切换/回滚前后差异）
QDRANT_URL=http://127.0.0.1:6333 COLLECTION=items_current go run . -brief
```

## 期望输出与真实输出

两层用同一组 11 个商品和对齐的三路召回顺序：

- 协同 `[i1 i2 i3 i4 i5]`、向量 `[i3 i6 i1 i7 i8]`、热门 `[i9 i2 i1 i10 i11]`
- RRF(k=60) top10：`i1 0.048139、i3 0.032266、i2 0.032258、i9 0.016393、i6 0.016129、i10 0.015625、i4 0.015625、i7 0.015625、i11 0.015385、i5 0.015385`
- 线性打分基线 A=0.4100 / B=0.4000；推新权重 A=0.3800 / B=0.6400
- MMR：λ=1.0 → `[i1 i3 i2 i9 i6 i10 i4 i7 i11 i5]`（前 3 位 1 个类目、相邻同类对 4）；λ=0.7 与 λ=0.5 → `[i1 i6 i10 i3 i2 i9 i4 i7 i11 i5]`（前 3 位 3 个类目、相邻同类对 4）
- 原理版与生产版逐行一致；Qdrant 内置 RRF 只融合 `collab`+`semantic` 两路，返回 `i1`/`i3` 并列 0.75，传 `"k":60` 分数不变
- 失败路径：缺 `hot_score` range 索引报 400、向量维度 3 对 2 报 400、集合不存在报 404、向量名写错报 400；生产版查 `items_missing` 打印 `ERROR: 协同召回失败: HTTP 404 ...` 退出码 1
- 别名切 `items_v2` 后 `hot=[i12 i11 i9 i2 i1]`、`top10=[i1 i12 i3 i2 i11 i6 i9 i4 i5 i7]`；切回 `items_v1` 后与切换前逐字一致

完整原文见 `raw/` 各文件。

## 浮动说明

- Qdrant v1.12.5 内置 `fusion=rrf` 对同分项（如 `i1`/`i3`、`i2`/`i6`）的顺序在多次相同查询间不稳定，实测观察到互换；因此正文只引用分数和集合内容，不把内置融合的同分顺序当断言。
- 生产版 Go 侧 `topN` 同分按 `item_id` 字典序升序，输出可复现；原理版用切片固定打印顺序，同样不依赖 `map` 遍历顺序。
- `hot_score` 的 `scroll order_by` 依赖 `hot_score` 的 range 索引；Qdrant 错误文案已按 raw 原文保留（含反引号）。
- 11 个 2 维向量只是教具，不能当作容量、延迟或召回率结论；真实容量与索引取舍见 44.18。
