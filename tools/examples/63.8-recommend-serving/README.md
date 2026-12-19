# 63.8 推荐模型谱系与上线方式 示例区

对应章节：[63.8 推荐模型：结构谱系与上线方式](../../../v2/L4-组件与技术/63-推荐系统/63.8-推荐模型谱系与上线方式.md)

本目录包含两层演示：

- `principle/`：只依赖 Go 标准库的原理版，按 100 万用户 / 10 万物品 / 64 维 / Top100 / 200→128→64→1 的假设计算三种上线方式的存储与单请求计算量，并手算 2 维 DIN 式注意力（3 条历史、2 个候选）。
- `production/`：真实组件最小生产链路：Redis 7（`redis:7-alpine`，实测 server 7.4.12）存预存结果、`qdrant/qdrant:v1.12.5` 存物品向量并做向量召回、Go 网关 + 实时特征服务（127.0.0.1:26384，带 `delay` 注入）做轻量打分。演示正常请求、四条失败路径（缺 key、维度不匹配、特征超时、Redis 宕机）和 v1↔v2 版本回退。
- `raw/`：全部真实回显归档（`00-principle-remote.txt`、`01-seed-remote.txt`、`02-prod-remote.txt`、`03-local-docker-build.txt`、`04-cleanup-remote.txt`）。

## 原理版跑法

前置：Go 1.24+（实测 Go 1.27.1 / 1.24，无第三方依赖）。

```bash
cd principle
gofmt -l .
go vet ./...
go run .
```

远程 Docker 跑法（Ubuntu 24.04.1 / Docker 29.10.2）：

```bash
docker run --rm -v "$PWD":/w -w /w golang:1.27.1-bookworm sh -lc 'gofmt -l . && go vet ./... && go run .'
```

## 生产版跑法

### 前置条件

- Linux 主机 + Docker（实测 Ubuntu 24.04.1，Docker 29.10.2；远程主机 1 核 1968MB，load 19–31）。
- 可用镜像：`golang:1.27.1-bookworm`（构建）、`alpine:3.20`（运行）、`redis:7-alpine`、`qdrant/qdrant:v1.12.5`。
- 只创建本轮自己的容器和网络：`luban638-net`、`luban638-redis`、`luban638-qdrant`、`luban638-app`；宿主端口 28638（网关）、26333（Qdrant）。

### 构建（源码校验 + 静态二进制）

远程主机负载高时，源码 `go vet` 在远程容器内可能编译很慢；本轮最终做法是：在本地 `golang:1.27.1-bookworm` 容器里完成源码 `gofmt` / `go vet` / `go run` 复核，再在本地交叉编译 linux/amd64 静态二进制上传远程容器运行。回显见 `raw/03-local-docker-build.txt`。

```bash
# 在仓库根目录
WORK=/tmp/luban638
mkdir -p "$WORK/bin"
(cd tools/examples/63.8-recommend-serving/principle && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$WORK/bin/principle" .)
(cd tools/examples/63.8-recommend-serving/production && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$WORK/bin/rec" .)
```

### 启动组件与灌数

```bash
docker network create luban638-net
docker run -d --rm --name luban638-redis --network luban638-net \
  redis:7-alpine redis-server --save "" --appendonly no
docker run -d --rm --name luban638-qdrant --network luban638-net \
  -p 127.0.0.1:26333:6333 -v "$WORK/qdrant":/qdrant/storage qdrant/qdrant:v1.12.5

# 灌入 v1 / v2 两套版本化数据
docker run --rm --network luban638-net -v "$WORK/bin":/bin638 alpine:3.20 \
  /bin638/rec -mode=seed -seed-version=v1
docker run --rm --network luban638-net -v "$WORK/bin":/bin638 alpine:3.20 \
  /bin638/rec -mode=seed -seed-version=v2
```

灌数关键回显（`raw/01-seed-remote.txt`）：

```text
seed redis rec:v1:popular -> [i1 i2 i3]
seed redis rec:v1:u1 -> [i2 i1]
seed redis rec:v1:u2 -> [i1 i3]
seed qdrant collection items_v1 -> 5 points (dim=4, distance=Dot)
```

### 启动网关与正常请求

```bash
docker run -d --rm --name luban638-app --network luban638-net \
  -p 127.0.0.1:28638:8080 -e REC_VERSION=v1 \
  -e QDRANT_COLLECTION=items_v1 -e MODEL_VERSION=v1 \
  -v "$WORK/bin":/bin638 alpine:3.20 /bin638/rec -mode=gateway -listen :8080

curl -s 'http://127.0.0.1:28638/recommend?u=u1'
```

正常回显关键字段（完整见 `raw/02-prod-remote.txt`）：

```json
{
  "version": "v1",
  "collection": "items_v1",
  "model_version": "v1",
  "candidate_source": "precomputed",
  "candidates": ["i3", "i1", "i2"],
  "vector_top": ["i1", "i2", "i3"],
  "ranked": ["i3", "i1", "i2"],
  "scores": {"i1": 0.4, "i2": 0.21, "i3": 0.54}
}
```

### 失败路径复现

```bash
# A：新用户无预存结果 → fallback_popular
curl -s 'http://127.0.0.1:28638/recommend?u=u999'
# B：查询向量维度错（3 维对 4 维）→ vector_search 降级，保留预存候选
curl -s 'http://127.0.0.1:28638/recommend?u=u1&qv=1,0,0'
# C：特征服务延迟 300ms 超过 100ms 预算 → feature_timeout，用离线折扣 0.10
curl -s 'http://127.0.0.1:28638/recommend?u=u1&delay=300'
# D：停 Redis → local_popular
docker rm -f luban638-redis
curl -s 'http://127.0.0.1:28638/recommend?u=u1'
```

对应关键回显：

```text
A: candidate_source=fallback_popular candidates=["i3","i1","i2"] degraded=["precomputed_miss"]
B: degraded=["vector_search"] errors=["qdrant search: HTTP 400: ... expected dim: 4, got 3 ..."] ranked=["i1","i2"]
C: degraded=["feature_timeout"] errors=3 条 context deadline exceeded scores={"i1":0.3,"i2":0.26,"i3":0.34}
D: candidate_source=local_popular degraded=["redis_unavailable"] errors=["redis: dial tcp: lookup luban638-redis ... server misbehaving"]
```

### 可退：v2 切换与 v1 回滚

```bash
# 切 v2
docker rm -f luban638-app
docker run -d --rm --name luban638-app --network luban638-net \
  -p 127.0.0.1:28638:8080 -e REC_VERSION=v2 \
  -e QDRANT_COLLECTION=items_v2 -e MODEL_VERSION=v2 \
  -v "$WORK/bin":/bin638 alpine:3.20 /bin638/rec -mode=gateway -listen :8080
curl -s 'http://127.0.0.1:28638/recommend?u=u1'
# 回滚 v1：把三个环境变量改回 v1 再重启即可
```

实测 v2：`ranked=["i5","i4","i2"]`，`scores={"i2":0.18,"i4":0.75,"i5":0.84}`；回滚 v1 后恢复 `ranked=["i3","i1","i2"]`，`scores={"i1":0.4,"i2":0.21,"i3":0.54}`。

### 清理

```bash
docker rm -f luban638-app luban638-qdrant luban638-redis
docker network rm luban638-net
rm -rf "$WORK"
```

本轮远程验证后已清理全部 `luban638-*` 容器、`luban638-net` 网络和 `/root/luban638-20261218` 目录，复核输出见 `raw/04-cleanup-remote.txt`；未删除远程既有镜像与既有容器。

## 假设与浮动说明

- 原理版假设：100 万用户、10 万物品、64 维 Embedding（float32，4 字节）、每人预存 Top100（每条物品 ID 4 字节）、排序模型 200→128→64→1；存储统一按 MiB = 1024×1024 字节。数字随假设参数线性变化：把 `users/items/dim/topK` 改掉，重跑即得新值。
- 注意力算例数据固定：历史 `{1,0}`、`{0,1}`、`{-1,0}`，候选 `{1,0}`、`{0,1}`。`exp` 与 softmax 输出保留三位小数，手算 0.665/0.245/0.090 与 0.212/0.576/0.212 逐位一致。
- 生产版演示数据固定 5 个物品 `i1..i5`、4 维向量；v1 权重 `[2.0,0.5,1.0]`，v2 权重 `[1.0,0.5,2.0]`；特征超时预算 100ms（真实线上常见 20–50ms，这里为共享单核机器留余量），Qdrant HTTP 超时 15s、Redis 5s。
- 远程主机实测 Ubuntu 24.04.1 / Docker 29.10.2，容器内 `redis:7-alpine` 为 Redis server 7.4.12，`qdrant/qdrant:v1.12.5` 为 Qdrant 1.12.5。远程负载高时源码 `go vet` 未在远程容器内完成，改用「本地源码 Docker 复核 + 交叉编译二进制上传远程运行」；`raw/03-local-docker-build.txt` 与 `raw/00-principle-remote.txt` 的源码数字逐字一致。