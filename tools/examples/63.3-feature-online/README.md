# 63.3-feature-online：特征与在线服务的原理版与生产版

对应节：[63.3 特征与在线服务：特征来源、线上线下一致性、20ms 取数](../../../v2/L4-组件与技术/63-推荐系统/63.3-特征与在线服务.md)。

两件交付物：

- **原理版**（纯 Go 标准库，`GO111MODULE=off go run main.go`）
  - `principle/consistency/main.go`：8 条样本（4 条成交、4 条未成交），算三遍 AUC——正常特征 `histCTR` 0.8125、泄漏特征 `finalAmount` 离线 1.0000、同一泄漏特征在线上预测时刻恒为 0 只有 0.5000；再对同一个缺失值按离线（填训练均值 0.10 → score 0.18，展示）与线上（误填 0 → score 0.10，不展示）两种口径打分。
  - `principle/latency/main.go`：50 个特征分三处来源（本地上下文 10、在线 KV 30、下游服务 10），手算 + 实跑对比串行（预算 116.5ms、50 次往返）、按源并行 + 批量（预算 80.0ms、12 次往返）、再合并下游接口（预算 8.0ms、3 次往返）。每次往返用 `time.Sleep` 模拟，同时用原子计数器数真实发生的往返次数。
- **生产版** `prod/main.go`：真实 Redis 7.4（`redis:7-alpine`，实测 `redis_version:7.4.12`）上存 30 个带版本前缀的在线 KV 特征（`feat:v1:...` / `feat:v2:...`，各 30 个，`EX 3600`）与版本指针 `cfg:feature_version`；Go 只用标准库按 Redis 文本协议发命令（生产上换 go-redis），实测：
  - 可抄：`redis-server --save "" --appendonly no --maxmemory 128mb --maxmemory-policy volatile-lru` + `SET ... EX 3600`；
  - 可验：`DBSIZE=61`；30 次 GET vs 1 次 MGET（命中均 30/30，均值均 0.245）；
  - 失败路径 A：本地起“只收连接不回字节”的假 Redis，30ms 超时 → 无降级返回 `i/o timeout`，有降级返回内存快照 `avg=0.245 degraded=true`；
  - 失败路径 B：DEL 掉 12 个 key → 命中 18/30；把 `nil` 当 0 均值 0.183（-25.3%），按离线口径填 0.20 均值 0.263（+7.3%）；
  - 可退：`SET cfg:feature_version v1` → 均值 0.195；切回 v2 并补回 12 个 key → 0.245。

## 验证环境

- 远程 Ubuntu 24.04.1 LTS（`Linux 6.8.0-48-generic x86_64`）+ Docker 29.10.2（用户提供的 `189.24.91.75`，1 核 1968 MB）；验证时宿主机 load average 约 16–23，被其他任务占得比较满（见 [`raw/03-env-remote.txt`](raw/03-env-remote.txt)）。
- 原理版与生产版 Go 镜像：`golang:1.27.1-bookworm`（`go version go1.27.1 linux/amd64`）。
- 生产版 Redis 镜像：`redis:7-alpine`（容器内 `redis_version:7.4.12`）。
- 远程只创建了容器 `luban633-redis`、`luban633-go*`（`--rm`）、网络 `luban633-net` 与目录 `/root/luban633-20261218`，验证后已清理（见 [`raw/04-cleanup-remote.txt`](raw/04-cleanup-remote.txt)），未删远程既有容器、公共镜像与文件。

## 原理版跑法

```bash
cd principle/consistency
docker run --rm --network none -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

cd ../latency
docker run --rm --network none -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

真实输出见 [`raw/00-principle-consistency-remote.txt`](raw/00-principle-consistency-remote.txt) 与 [`raw/01-principle-latency-remote.txt`](raw/01-principle-latency-remote.txt)（`gofmt -l .` 无输出、`go vet OK`）。关键结果：

```text
离线·正常特征 histCTR             AUC = 0.8125
离线·泄漏特征 finalAmount         AUC = 1.0000
线上·finalAmount 预测时刻恒为 0    AUC = 0.5000
缺失值口径：离线填 0.10 → 0.18（展示）；线上误填 0 → 0.10（不展示）

串行 = 116.5ms；按源并行+批量 = 80.0ms；再合并下游 = 8.0ms
往返次数：50 次 → 12 次 → 3 次
```

## 生产版跑法

把本目录放到远程主机 `/root/luban633-20261218` 后执行 `bash prod/run-remote.sh`（脚本会创建网络、起 Redis、跑 `gofmt` / `go vet` / `go run`）：

```bash
docker network create luban633-net
docker run -d --rm --name luban633-redis --network luban633-net --memory 256m \
  redis:7-alpine redis-server --save "" --appendonly no \
  --maxmemory 128mb --maxmemory-policy volatile-lru
docker exec luban633-redis redis-cli INFO server | grep -E '^(redis_version|os|tcp_port):'

docker run --rm --network luban633-net -v "$PWD/prod":/work -w /work \
  golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go -addr luban633-redis:6379'
```

完整回显见 [`raw/02-prod-remote.txt`](raw/02-prod-remote.txt)：

| 步骤 | 真实输出 |
|---|---|
| 启动 Redis | `redis_version:7.4.12`、`os:Linux 6.8.0-48-generic x86_64`、`tcp_port:6379` |
| 可抄：写两套特征 + 版本指针 | `DBSIZE = 61`（60 个特征 + 1 个指针） |
| 可验：30 次 GET vs 1 次 MGET | 30 GET：命中 30/30，151.106ms，均值 0.245；1 MGET：命中 30/30，4.986ms，均值 0.245 |
| 失败路径 A：Redis 卡死 30ms 超时 | 无降级：31.4ms → `i/o timeout`；有降级：返回内存快照 `avg=0.245 degraded=true`，请求成功 |
| 失败路径 B：12 个 key 缺失 | 命中 18/30；`nil` 当 0 均值 0.183（-25.3%）；按离线口径填 0.20 均值 0.263（+7.3%） |
| 可退：版本指针切回 v1 | 均值 0.195（命中 30/30）；切回 v2 并补回 12 个 key → 0.245 |

## 数字解读与可复跑

- **远程墙钟时间会被宿主机负载放大**：验证时 1 核机器 load average 约 22，原理版 `time.Sleep` 的实测列是 313.5 / 110.8 / 8.9 ms，生产版 30 次 GET 是 151.106ms。可靠的结论是**预算列**（116.5 / 80.0 / 8.0ms）、**真实往返次数**（50 / 12 / 3）和“30 次 GET 对 1 次 MGET”的次数差；正文已按这个口径写明，不拿被拉长的墙钟时间当结论。
- 缺失值数字可复算：v2 的 30 个特征值是 `0.10 + 0.01×i`（i=0..29），均值 0.245；删掉前 12 个（0.10..0.21，合计 1.86）后，`nil` 当 0 时 `(7.35-1.86)/30 = 0.183`，按 0.20 填时 `(5.49+2.40)/30 = 0.263`。
- 生产版 `prod/main.go` 的 `-mode` 可拆开单跑：`seed` / `verify` / `timeout` / `missing` / `rollback`；默认 `all` 顺序跑全部并恢复现场（切回 v2、补回被 DEL 的 12 个 key）。
- 只需变更 `sources` 表（来源、数量、单次耗时、是否可批量）里的数字，原理版手算与预算会跟着重算；Redis 版改 `value()` 即可换一套特征值。