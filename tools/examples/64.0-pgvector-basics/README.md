# 64.0-pgvector-basics：这一节所有命令的可跑环境

[64.0 向量库上手：pgvector / Milvus](../../../v2/L4-组件与技术/64-机器学习系统/64.0-向量库上手.md) 的两层演示。

## 环境（2026-12-12 远程实测）

- 服务器：Ubuntu 24.04.1 LTS，x86_64，**1 核 / 1.9 GB 内存**（这台机器同时跑别的实验容器时，延迟会明显变差）
- Docker 29.10.2
- 镜像 `pgvector/pgvector:pg17`（实测 PostgreSQL **17.12** / pgvector **1.0.0**），tag 钉死到 pg17
- Go 1.24.5（服务器编译 `bench`）、Go 1.27.1（本机跑 `principle`）
- 端口只绑回环：`127.0.0.1:55432` → 容器 5432
- 容器限额：`--memory 512m --cpus 1`
- 数据落命名卷 `pgv640data`，退场时一起删

## 目录

| 文件 | 是什么 |
|---|---|
| `run.sh` | 一键跑完：装 → 起 → 连 → 验 1–4 → 五条失败路径（约 4 分钟） |
| `teardown.sh` | 退场：删容器、删卷、确认端口释放 |
| `sql/01-enable.sql` | 开扩展 + 看版本 + 看 `vector` 类型 |
| `sql/02-small.sql` | 6 条 3 维向量：建表、写入、按余弦取前 3（与原理版对拍） |
| `sql/03-tables.sql` | 大表 `docs_big`（768 维）与评测查询表 `queries` |
| `sql/04-index.sql` | 建 ivfflat（lists=20）+ ANALYZE |
| `sql/05-explain.sql` | 四种执行计划：全表扫 / probes=1 / 5 / 20 |
| `sql/06-hnsw.sql` | 删 ivfflat、建 hnsw（m=16, ef_construction=64） |
| `sql/07-size.sql` | 表/TOAST/索引占用 + 走索引的计划 |
| `sql/08-fail.sql` | 五条真实失败路径（扩展没开、维度不符、opclass 错配、空表建索引、超 2000 维） |
| `bench/main.go` | 造 2 万条 768 维语料、灌库、量 `recall@k` 与 p50 延迟 |
| `principle/main.go` | 原理版：6 条 3 维向量手算余弦，零依赖 |
| `principle-raw.txt` | 原理版真实输出 |
| `raw.txt` | 生产版完整回显（五步 + 五条失败路径原文） |
| `teardown-raw.txt` | 退场回显 |

## 怎么跑

```bash
./run.sh          # 装 → 起 → 连 → 验 → 失败路径，约 4 分钟（1 核机器）
./teardown.sh     # 退场
cd principle && go run .   # 原理版，不需要数据库
```

`run.sh` 只碰 `pgv640` 容器与 `pgv640data` 卷，不动机器上别的容器。重跑会先删容器和卷，从零开始。

## 实测数字（这台 1 核机器）

| 场景 | 结果 |
|---|---|
| 灌 20000 条 768 维 | 14.4 s |
| 建 ivfflat（lists=20） | 2.2 s |
| 建 hnsw（m=16, ef=64） | 18.7 s，中途报 `hnsw graph no longer fits into maintenance_work_mem after 17699 tuples` |
| 全表扫 top-10（2 万条） | 189.0 ms |
| ivfflat probes=1 | 2.9 ms，recall@10 = 0.864 |
| ivfflat probes=5 | 29.7 ms，recall@10 = 1.000 |
| ivfflat probes=20 | 优化器改走 Seq Scan，183.3 ms |
| hnsw ef_search=10 / 100 / 200 | 1.7 / 2.3 / 2.2 ms，recall 0.756 / 0.928 / 0.956 |
| 占用 | heap 3280 kB + TOAST 78 MB + 索引 78 MB = 161 MB |

## 几个必须知道的坑

1. **opclass 必须和运算符配对**：`<=>` 配 `vector_cosine_ops`。配错不报错，只是永远 `Seq Scan`（`sql/08-fail.sql` ③ 有原文）。
2. **先灌数据再建索引**：空表建 ivfflat 会报 `ivfflat index created with little data`，召回率低得莫名其妙。
3. **`probes` 调到簇总数会丢索引**：优化器成本估算认为它比全表扫还贵，直接 `Seq Scan`。调参必须看 `EXPLAIN`。
4. **pgx 预编译会缓存执行计划**：连接串要带 `?default_query_exec_mode=simple_protocol`，否则 `SET enable_indexscan=off/on` 对已缓存的计划无效，召回会算出假 1.000。
5. **维度上限 2000 才能建索引**：3072 维报 `vector column cannot have more than 2000 dimensions for hnsw index`，要换 `halfvec`。
6. **`docker rm` 不删卷**：只删容器，下次同名容器起来连的还是旧数据。

## 这里的向量是怎么来的

`bench` 用的是**替身编码器**：每个词有一个由哈希确定的固定 768 维方向，句子向量 = 各词方向相加再归一化。它没有语义理解能力，只保证两件事——维度与真模型一致（768）、同一句话每次结果完全一致（可复跑）。

真实生产里这一列由 embedding 模型产出（见 64.7），写进数据库之后的 SQL 一个字都不用改。换模型时维度变了，列和索引都要重建。
