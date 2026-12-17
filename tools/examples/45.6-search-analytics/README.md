# 45.6-search-analytics：聚合、doc_values 与更新删除实测

对应正文：[45.6 聚合、字段数据与更新删除](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.6-聚合字段数据与更新删除.md)。

## 跑法

前置：Docker（macOS arm64 实测 Docker 29.9.2），Elasticsearch 8.15.3 单节点，安全关闭仅用于本机实验。

```bash
cd tools/examples/45.6-search-analytics
bash setup.sh          # 起 es456 容器（127.0.0.1:9200）
bash run.sh > raw.txt 2>&1
bash teardown.sh       # 删容器与数据卷
```

## 文件

| 文件 | 内容 |
|---|---|
| `setup.sh` | 起 `es456`（`docker.elastic.co/elasticsearch/elasticsearch:8.15.3`，512m 堆，单节点） |
| `gen.py` | 生成 30 000 条订单 NDJSON：3 主分片，`user_id` 实际 4988 个不同值 |
| `run.sh` | 建索引/批量写入；`terms` 误差上界；`cardinality` 精度；`date_histogram`；`nested` 聚合；`text` 聚合报错；`doc_values:false` 聚合报错；5 次更新 + `_forcemerge`；`_seq_no`/`_primary_term` 409 冲突 |
| `raw.txt` | 原始回显（本机 2026-12-18） |

## 会漂的数

- `doc_count`/`cardinality` 依赖 `gen.py` 的固定随机种子（`seed=4556`），同机重跑一致；不同 ES 版本 HLL 实现可能相差几个。
- 文档大小单位是字节，不同 ES 版本的 Lucene 版本会略有差异；段编号以下划线开头，每次重建索引会变。
