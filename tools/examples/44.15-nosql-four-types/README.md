# 44.15 NoSQL 四类：可复跑示例

对应正文：[44.15 NoSQL 四类：KV、文档、列族、图](../../../v2/L4-组件与技术/44-数据库/44.15-NoSQL四类.md)

同一批 6 笔订单（u1 买 i1/i2，u2 买 i1/i3，u3 买 i2/i3），先看四种布局各碰多少元素，再用四个真实组件跑同一批数据。所有输出都来自本机实测，原始回显在 `raw/`。

## 0. 原理版（不依赖 Docker）

```bash
go run code/principle.go
```

需要 Go 1.24+（实测 Go 1.27.1，macOS / Apple M1）。输出见 `raw/principle.txt`：按订单号取 KV 碰 1 个 key；查 u1 最近 2 单，KV 全扫 6 个 key、文档读 1 个文档、列族前缀扫 2 行；从 i1 走两跳，图访问 4 个新顶点。

## 1. 四个真实组件（本机 Docker）

镜像从 `docker.m.daocloud.io` 镜像站前缀拉取，容器内仍是官方镜像。四个容器名和端口互不冲突，可以同时在跑。

```bash
# KV：Redis 7.4-alpine
docker run -d --name luban4415-redis -p 16379:6379 \
  redis:7.4-alpine redis-server --save '' --appendonly no
sh code/redis-demo.sh | tee raw/redis.txt

# 文档：MongoDB 8.0
docker run -d --name luban4415-mongo -p 17017:27017 \
  docker.m.daocloud.io/library/mongo:8.0
sh code/mongo-demo.sh | tee raw/mongodb.txt

# 列族：Cassandra 5.0.9（镜像标签 5.0）
docker run -d --name luban4415-cassandra -p 19042:9042 \
  -e MAX_HEAP_SIZE=512M -e HEAP_NEWSIZE=128M \
  docker.m.daocloud.io/library/cassandra:5.0
sh code/cassandra-demo.sh | tee raw/cassandra.txt

# 图：Neo4j 5.26.35（镜像标签 5.26-community）
docker run -d --name luban4415-neo4j -p 17474:7474 -p 17687:7687 \
  -e NEO4J_AUTH=neo4j/luban4415 \
  -e NEO4J_server_memory_heap_initial__size=256m \
  -e NEO4J_server_memory_heap_max__size=256m \
  -e NEO4J_server_memory_pagecache_size=128m \
  docker.m.daocloud.io/library/neo4j:5.26-community
sh code/neo4j-demo.sh | tee raw/neo4j.txt
```

Go 客户端版 KV 程序在 `prod-redis/`（go-redis v9.7.3），需要先起 Redis，再：

```bash
cd prod-redis && go mod tidy && go run .
```

输出见 `raw/redis-go.txt`。它用 `KEYS` 而不是 `SCAN`，只为在 4 个 key 时方便演示；生产 key 多时一定用 `SCAN`。

## 2. 实测要点

| 组件 | 版本 | 关键回显 |
|---|---|---|
| Redis | 7.4-alpine | `GET order:o4` → `u2|i3`；`HGET` 字符串 key 报 `WRONGTYPE`；`EX 60` 后 `TTL`=60 |
| MongoDB | 8.0 | 无索引 `COLLSCAN`/docs=6/keys=0；建 `{user:1}` 后 `FETCH`+`IXSCAN`/docs=2/keys=2；`$push` 前后 `avgObjSize` 67→77→67 |
| Cassandra | 5.0.9 | 按 `order_id` 做 partition key 时 `WHERE user_id='u1'` 被拒（code=2200）；`ALLOW FILTERING` 可跑但是全扫；按 `(user_id,bucket)` 建表前缀查 2 行 |
| Neo4j | 5.26.35 | 6 顶点 6 边；i1 两跳返回 i2/i3/u1/u2 四个顶点；按 `name` 建索引前后 `PROFILE` 的 `DbHits` 7→2 |

## 3. 浮动说明

- `SCAN`/`KEYS` 返回顺序不保证固定，正文只数 key 的个数，不依赖顺序。
- MongoDB 的 `avgObjSize` 是集合统计值，本例集合里只有一个文档，所以等于该文档字节；正常集合要用 `$bsonSize` 或单独统计。
- Cassandra 的 `ALLOW FILTERING` 结果顺序不稳定，行数才是判据。
- `PROFILE` 的 `DbHits` 与数据规模、缓存状态有关，7→2 只说明同一查询建索引后访问次数下降，不是绝对耗时。

## 4. 清理

本机实验结束后，手动删除本次创建的容器与镜像（不删其他实验对象）：

```bash
docker rm -f luban4415-redis luban4415-mongo luban4415-cassandra luban4415-neo4j
docker rmi redis:7.4-alpine docker.m.daocloud.io/library/mongo:8.0 \
  docker.m.daocloud.io/library/cassandra:5.0 docker.m.daocloud.io/library/neo4j:5.26-community
```

若 `redis:7.4-alpine` 被其他容器占用，`docker rmi` 会拒绝删除；不要加 `-f` 去影响别人的实验，留着即可。本次清理时就是这种情况：Redis 镜像被另外三个实验容器占用，未删除。
