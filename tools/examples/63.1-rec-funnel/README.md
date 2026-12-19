# 63.1 推荐系统架构：漏斗分层与延迟预算（原理版 + 生产版示例）

配套章节：[63.1 推荐系统架构](../../../v2/L4-组件与技术/63-推荐系统/63.1-推荐系统架构.md)

本目录给出两套可直接运行的代码：

- **原理版**（[principle/main.go](./principle/main.go)，157 行，单文件无依赖）：把「千万条候选怎么变成十条」的漏斗分层和延迟预算用纯 Go 算术算出来，用来核对每层候选数、每层耗时和预算闭合。
- **生产版**（[prod/](./prod/)）：Redis 7 + Go 1.27 服务，真实跑三路召回、粗排、精排 HTTP 调用、重排去重/多样性、超时降级、兜底、Redis 故障切换与开关回退。

## 目录结构

```
63.1-rec-funnel/
├── principle/main.go            原理版：漏斗分层 + 延迟预算手算
├── prod/
│   ├── Dockerfile               golang:1.27.1-bookworm 构建 → scratch 运行
│   ├── go.mod                   module luban631，go 1.27
│   ├── run-remote.sh            一键实跑脚本（12 段：正常→故障→恢复→回退→清理）
│   ├── internal/redisx/redis.go 纯标准库 RESP 客户端，16 空闲连接池
│   └── cmd/
│       ├── seed/main.go         灌入 2000 物品 / 热榜 / 新品 / 类目标签 / 开关
│       ├── feature/main.go      精排服务 :8081（FAULT_DELAY_MS 故障注入）
│       ├── rec/main.go          推荐在线服务 :8080（召回→粗排→精排→重排→兜底）
│       └── bench/main.go        并发压测：p50/p95/p99 + 降级原因分布
└── raw/
    ├── 00-remote-env.txt        远程 Ubuntu 环境证据
    ├── 00-principle-remote.txt  原理版远程实跑回显
    └── 01-prod-local.txt        生产版本机 Docker 全流程回显
```

## 原理版

```bash
docker run --rm -v "$PWD/principle:/src" -w /src golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

实测走的是远程 Ubuntu 24.04（1 核 / 1968MB）上的 `golang:1.27.1-bookworm`，回显见 [raw/00-principle-remote.txt](./raw/00-principle-remote.txt)。关键输出：

```
阶段                 候选                 缩小         耗时算式                       耗时ms     累计ms
召回（5路并行）           10000000 → 2000    5000x      max(25,20,15,10,8)         25.0     25.0
粗排                 2000 → 200         10x        2000×0.005                 10.0     35.0
精排                 200 → 20           10x        200×0.15                   30.0     65.0
重排                 20 → 8             2x         20×0.25                     5.0     70.0
端到端 200ms = 网关 10 + 特征 20 + 网络 30 + 兜底预留 20 + 模型预算 120
模型链路 70ms / 模型预算 120ms → 余量 50ms
精排单条 0.15 → 0.40ms：精排 80ms，链路 120ms，余量 0ms（< 兜底预留 20ms）→ 超支
降级：精排候选 200 → 100，精排 40ms，链路 80ms，余量 40ms（≥ 20ms）→ 预算闭合
多路召回：串行 78ms（25+20+15+10+8） / 并行 25ms（取最慢一路）→ 省 53ms
去重：5 路共 2500 条 → 去重后 2000 条（重复 500 条）
```

注意重排结果是 8 条而不是 10 条：`fine top20` 里只出现了 4 个类目，每类最多 2 条，多样性约束把结果压到了 8 条。这正好解释了生产版为什么需要放宽类目上限来凑满 10 条。

## 生产版

一条命令（默认用本机 Docker 跑；在远程 Linux 上执行同一脚本即可）：

```bash
cd prod
REDIS_IMAGE=redis:7.4.2-alpine HOST_PORT=18080 bash run-remote.sh
```

脚本只创建/清理自己前缀的资源（`luban631-net`、`luban631-app:1.0`、`luban631-rec`、`luban631-feature`、`luban631-redis`），末尾输出残留计数。完整 12 段输出见 [raw/01-prod-local.txt](./raw/01-prod-local.txt)。

### 实测环境说明

- 远程 Ubuntu 服务器（`root@189.24.91.75`，内核 6.8，1 核 / 1968MB 内存，可用约 605MB，load average 约 20，还并行跑着其他任务的 `golang:1.27.1-bookworm` 容器，见 [raw/00-remote-env.txt](./raw/00-remote-env.txt)）只完成了原理版实跑；生产版的 `go vet ./...` 与构建在此负载下 10 分钟未结束，因此生产版回退到**本机 Docker 29.9.2（macOS arm64，8 CPU）**完整跑通，Redis 介质与生产一致的 `redis:7.4.2-alpine`（Redis server 7.4.2）。

### 关键实测结果

| 场景 | 请求量 | 成功率 | 降级率 | p50 | p99 | 降级原因 |
| --- | --- | --- | --- | --- | --- | --- |
| 正常（预热 20 后） | 100 | 100/100 | 0% | 6.2ms | 24.9ms | — |
| 故障 A：精排注入 300ms 延迟（超时 35ms） | 40 | 40/40 | 100% | 39.4ms | 58.5ms | `fine_timeout:40` |
| 故障 B：Redis 停止 | 20 | 20/20 | 100% | 17.0ms | 50.6ms | `recall_failed:20` |
| 开关回退：`rec:cfg:mode=hot_only` | 20 | 20/20 | 100% | 1.5ms | 22.0ms | `mode_hot_only:20` |

正常单请求返回 10 条（5 条运动 + 5 条数码），`rec` 日志：

```
[rec] uid=u1 mode=full degraded=false candidates=1400 recall=2.4ms coarse=0.3ms fine=9.9ms rerank=0.0ms diversity_cap=5 items=10 total=15.1ms
```

故障 A（精排延迟 300ms）单请求：

```
degraded:true  reason:"fine_timeout"  fallback_source:"redis:rec:hot"  mode:"full"  items:10
[rec] uid=u1 mode=full degraded=true reason=fine_timeout fallback_source=redis:rec:hot items=10 total=39.8ms
```

精排服务恢复后，第一次请求即回到 `degraded=false mode=full items=10 elapsed_ms=17.3`。

故障 B（Redis 停止）：

```
degraded:true  reason:"recall_failed"  fallback_source:"memory:last_good"  mode:"full"  items:10
[rec] uid=u1 mode=full degraded=true reason=recall_failed fallback_source=memory:last_good items=10 total=16.3ms
```

Redis 重启后，连接池里挂着旧连接：第一个请求降级，`reason:fine_http_502 fallback_source:redis:rec:hot`，第二个请求即恢复 `degraded=false mode=full items=10 elapsed_ms=5.2`。

开关回退：

```
degraded:true  reason:"mode_hot_only"  fallback_source:"redis:rec:hot"  mode:"hot_only"  items:10  
[rec] uid=u1 mode=hot_only degraded=true reason=mode_hot_only fallback_source=redis:rec:hot items=10 total=0.4ms
```

改回 `redis-cli SET rec:cfg:mode full` 后，下一次请求 `degraded=false mode=full items=10 elapsed_ms=21.6`。

### 清理

脚本的 `cleanup` 会删除自己创建的全部容器、网络与镜像。回显：

```
containers_left=       0
networks_left=       0
images_left=       0
```

## 边界

- 这是单机演示，不是多副本集群；故障切换靠进程内快照与 Redis 热榜兜底，不模拟主从切换。
- 精排服务是 `score = 0.7×quality + 0.3×coarse` 的计算服务，不是 GPU 深度模型；用来验证「精排超时/失败必须有界降级」的架构约束。
- `feature` 的 `FAULT_DELAY_MS` 是故障注入开关，只用于实验。
- 数据为确定性构造：2000 个物品、5 个类目、`u1` 的标签为 `数码`、`运动`。