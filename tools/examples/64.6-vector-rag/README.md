# 64.6 向量检索与 RAG：示例与原始回显

对应正文：[v2/L4-组件与技术/64-机器学习系统/64.6-向量检索与RAG.md](../../../v2/L4-组件与技术/64-机器学习系统/64.6-向量检索与RAG.md)

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：2 个簇、6 条二维向量，手算 IVF 的 nprobe 换 recall（纯 Go 标准库，79 行） |
| `bench/main.go` | 基准版：5000 条 32 维向量、50 个簇、top-10，量 nprobe 与 recall@10 |
| `production/demo.sh` | 生产版：Qdrant 1.12.4 的建集合、写入、召回前过滤、两条失败路径、坏批次删除、别名换版回退 |
| `run.sh` | 一键在远程/本地 Docker 里跑原理版与生产版 |
| `teardown.sh` | 删本轮容器、临时文件与 qdrant 镜像 |
| `raw/00-principle-docker.txt` | 远程 Ubuntu 24.04.1 / Docker 29.10.2 / `golang:1.24.5-alpine`（`--network none`）实跑原理版回显（正文直引精简版） |
| `raw/00-go-docker.txt` | 同一轮实跑完整回显（含环境头、Go 版本、gofmt/vet 与原理版输出） |
| `raw/01-bench-docker.txt` | 同一 Go 容器实跑基准回显 |
| `raw/01-go-native.txt` | 远程 Go 1.24.5 原生跑基准回显（对照） |
| `raw/02-qdrant-docker.txt` | 远程 Ubuntu 24.04.1 / Docker 29.10.2 / `qdrant/qdrant:v1.12.4` 生产版完整回显 |
| `raw/03-cleanup-remote.txt` | 远程验证结束后的清理记录与残留核对 |

## 跑法

### 原理版（Go 容器）

```bash
cd principle
docker run --rm --network none -v "$PWD":/w -w /w golang:1.24.5-alpine \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

期望输出（与手算逐项一致）：

```text
查询 q=(1.5,0.0)
q 到簇心距离：A=1.500  B=2.500 → 最近簇=A
暴力 top-2（全量 6 条）：[1 5]
nprobe=1 扫描 3 条 → 返回 [1 3]  recall@2=1/2=0.500
nprobe=2 扫描 6 条 → 返回 [1 5]  recall@2=2/2=1.000
```

### 基准版

```bash
cd bench
docker run --rm --network none -v "$PWD":/w -w /w golang:1.24.5-alpine \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

期望输出：nprobe 1/5/10/20/50 的 recall@10 分别为 0.598/0.836/0.923/0.981/1.000，平均扫描量 100/502/1007/2008/5000。

### 生产版（Qdrant 1.12.4）

需要 Docker、curl、jq。先起容器（钉死版本，端口只绑本机）：

```bash
docker run -d --name luban646-qdrant --memory 512m --cpus 1 \
  -p 127.0.0.1:16333:6333 qdrant/qdrant:v1.12.4
for i in $(seq 1 30); do curl -sf http://127.0.0.1:16333/healthz >/dev/null && break; sleep 1; done
bash production/demo.sh
```

或直接 `bash run.sh`（会按顺序跑原理版、基准版、起 Qdrant 并跑 demo）。

关键期望结果：

- 版本 `1.12.4`，`healthz check passed`；
- 不过滤 top-2：id 1（score 0.5）、id 5（score 2.0），与原理版暴力真值 `[1 5]` 一致；
- 召回前过滤 `tenant=t1`：id 1（0.5）、id 3（2.0615528），t2 的 id 5 不再出现；
- 维度写错：HTTP 400，`expected dim: 2, got 3`；集合名写错：HTTP 404，`Collection 'docs_missing' doesn't exist`；
- 误灌 id 7/8：count 8、top-2 被 7/8 占满；按 `has_id=[7,8]` 删除后 count 6、top-2 恢复 id 1/5；
- 别名 docs_current 从 docs_v1 切到 docs_v2：top-1 由 id 1 变为 id 9；再切回 docs_v1：top-1 恢复 id 1。

### 收尾

```bash
bash teardown.sh
```

只删本示例创建的容器 `luban646-qdrant`、临时文件 `/tmp/luban646-body.json` 与本轮拉取的 `qdrant/qdrant:v1.12.4` 镜像；不会动服务器上其他容器或数据。远程验证结束后已删除 `/root/luban646-20261218/` 与 `gocache/`。