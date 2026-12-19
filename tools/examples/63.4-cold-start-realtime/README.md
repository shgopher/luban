# 63.4 冷启动与实时性：可运行示例

本目录对应 [`v2/L4-组件与技术/63-推荐系统/63.4-冷启动与实时性.md`](../../../v2/L4-组件与技术/63-推荐系统/63.4-冷启动与实时性.md)。原理版用不到 40 行 Go 对同一批 10 / 100 个新物品手算 6 步并跑 20000 次曝光，比较 ε-greedy、UCB1、随机三种策略；生产版用 Redis 7.4.12 + 两个 Go HTTP 服务实例，在远程 Ubuntu 的 Docker 上跑出全局 5% 探索配额、实时 CTR / 最近点击类目窗口、三条真实失败路径和一条配置开关退路。

## 目录

| 路径 | 内容 |
|---|---|
| `principle/main.go`、`principle/go.mod` | 原理版：3 臂 6 步手算 trace + 10 / 100 臂 20000 次曝光三策略对比 |
| `prod/main.go`、`prod/go.mod`、`prod/go.sum`、`prod/Dockerfile` | 生产版 Go 服务（`/recommend`、`/event`、`/healthz`、`-seed`）与镜像定义（`golang:1.27.1-bookworm` 构建，`FROM scratch` 运行） |
| `loadgen/main.go`、`loadgen/go.mod` | 并发负载生成器，用来复现非原子配额超发 |
| `phases.sh` | 分阶段实测脚本：`setup` / `a` / `b` / `c` / `d` / `e` / `f` / `all` |
| `logs/remote/` | 本轮远程实测的原始回显：`principle-raw.txt`、`prod-quota.txt`、`prod-fail-naive.txt`、`prod-fail-fixedkey.txt`、`prod-fail-redisdown.txt`、`prod-rollback.txt`、`prod-realtime.txt` 等 |

## 实测环境

- 远程 Ubuntu 24.04.1 LTS x86_64，1 核，1.9 GiB 内存（4 GiB 交换空间），Docker 29.10.2
- 构建镜像 `golang:1.27.1-bookworm`（`go1.27.1 linux/amd64`）；生产版以 `GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 编译成静态二进制，打进 `scratch` 镜像 `luban634-app:1.0`
- Redis 镜像 `redis:7-alpine`（回显 `redis_version:7.4.12`），容器名 `luban634-redis`，容器网络 `luban634-net`
- Go 客户端 `github.com/redis/go-redis/v9 v9.24.1`；两个应用实例 `luban634-app1`（宿主机 18081）、`luban634-app2`（18082）

## 跑法

### 原理版（不需要 Redis，也不需要网络）

```bash
docker run --rm --network none -v "$PWD/principle":/app -w /app golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && go vet ./... && go build -o demo . && ./demo'
```

真实输出（`logs/remote/principle-raw.txt`）：

```text
gofmt=
go version go1.27.1 linux/amd64
=== 手算对照：3 个臂，前 3 步各曝光一次（A 0/1、B 1/1、C 0/1），第 4、5 步不中，第 6 步中 ===
step strategy    pick  mean    bonus   score   click after
1    eps-greedy  A     0.000   0.000   0.000   0     A 0/1
2    eps-greedy  B     0.000   0.000   0.000   1     B 1/1
3    eps-greedy  C     0.000   0.000   0.000   0     C 0/1
4    eps-greedy  B     1.000   0.000   1.000   0     B 1/2
5    eps-greedy  B     0.500   0.000   0.500   0     B 1/3
6    eps-greedy  B     0.333   0.000   0.333   1     B 2/4
1    ucb1        A     0.000   0.000   0.000   0     A 0/1
2    ucb1        B     0.000   0.000   0.000   1     B 1/1
3    ucb1        C     0.000   0.000   0.000   0     C 0/1
4    ucb1        B     1.000   1.482   2.482   0     B 1/2
5    ucb1        B     0.500   1.177   1.677   0     B 1/3
6    ucb1        A     0.000   1.794   1.794   1     A 1/2

=== 10 个新物品、20000 次曝光（最优物品真实 CTR 16.4%）===
策略                 点击         相对上界
eps-greedy(0.1)    3013       91.6%
UCB1               2501       76.1%
random             1632       49.6%

=== 100 个新物品、20000 次曝光（最优物品真实 CTR 19.9%）===
策略                 点击         相对上界
eps-greedy(0.1)    3700       92.8%
UCB1               2524       63.3%
random             2139       53.6%
```

### 生产版（Docker + Redis 7.4.12 + 两个 Go 实例）

在 Linux 主机上（本次在远程 Ubuntu 上执行；本地 Docker 也可跑，但需按本机架构编译 `loadgen`）：

```bash
# 0. 编译生产版二进制与 loadgen（Linux 目标）
docker run --rm -v "$PWD/prod":/src -w /src -v "$PWD/.build":/out \
  -e CGO_ENABLED=0 -e GOOS=linux -e GOARCH=amd64 golang:1.27.1-bookworm \
  sh -c 'go mod tidy && go vet ./... && go build -trimpath -ldflags "-s -w" -o /out/recsvc .'
docker run --rm -v "$PWD/loadgen":/src -w /src -v "$PWD/.build":/out \
  -e CGO_ENABLED=0 -e GOOS=linux -e GOARCH=amd64 golang:1.27.1-bookworm \
  sh -c 'go vet ./... && go build -o /out/loadgen .'

# 1. 构建运行镜像（FROM scratch，只 COPY recsvc）
mkdir -p .build/ctx && cp .build/recsvc .build/ctx/recsvc
cat > .build/ctx/Dockerfile <<'EOF'
FROM scratch
COPY recsvc /recsvc
ENTRYPOINT ["/recsvc"]
EOF
docker build -t luban634-app:1.0 .build/ctx

# 2. 起 Redis、种子数据与两个应用实例
docker network create luban634-net
docker run -d --name luban634-redis --network luban634-net --network-alias luban634-redis \
  -p 127.0.0.1:16379:6379 redis:7-alpine redis-server --save "" --appendonly no
docker run --rm --network luban634-net -e REDIS_ADDR=luban634-redis:6379 luban634-app:1.0 -seed
docker run -d --name luban634-app1 --network luban634-net -p 127.0.0.1:18081:8080 \
  -e INSTANCE=app1 -e REDIS_ADDR=luban634-redis:6379 -e QUOTA_PER_MIN=10 -e EPSILON_PCT=10 luban634-app:1.0
docker run -d --name luban634-app2 --network luban634-net -p 127.0.0.1:18082:8080 \
  -e INSTANCE=app2 -e REDIS_ADDR=luban634-redis:6379 -e QUOTA_PER_MIN=10 -e EPSILON_PCT=10 luban634-app:1.0

# 3. 分阶段实测（a 配额 / b 非原子 / c 固定 key / d Redis 卡住 / e 开关回退 / f 实时特征）
LOADGEN="$PWD/.build/loadgen" LOGS="$PWD/logs/remote" bash phases.sh a
LOADGEN="$PWD/.build/loadgen" LOGS="$PWD/logs/remote" bash phases.sh b
# ... c d e f 同理；all 会连跑 a-f（含跨分钟等待，耗时约 2-3 分钟）
```

服务接口（可直接用 curl 复现单次请求）：

```bash
# 推荐：user 为任意用户编号，rid 为请求编号（决定探索抽签结果）
curl -s "http://127.0.0.1:18081/recommend?user=u1&rid=r1"
# 上报一次曝光或点击
curl -s -X POST -d '{"user":"u2","item":"item-05","type":"click"}' http://127.0.0.1:18081/event
# 只读查看 Redis 键
docker exec luban634-redis redis-cli get rec:quota:$(($(date +%s)/60))
docker exec luban634-redis redis-cli hgetall rec:ctr:live:item-04
docker exec luban634-redis redis-cli hgetall rec:recent:u2:cat:$(($(date +%s)/60))
# 探索开关（可退）
docker exec luban634-redis redis-cli set rec:cfg:explore 0
docker exec luban634-redis redis-cli set rec:cfg:explore 1
```

关键真实回显见正文各节引用与 `logs/remote/`：阶段 A 200 次请求 10 次探索（5.0%，两个实例各 5）；阶段 B 非原子写法 220 个候选放行 150 个、Lua 写法放行 10 个；阶段 C 固定 key 第二轮（下一分钟）0 次探索且 `TTL rec:quota=-1`；阶段 D `docker pause luban634-redis` 后两个实例均 HTTP 200 降级（耗时 0.156 秒 / 0.176 秒）；阶段 E `explore 0` 停探索、`1` 恢复 5.0%；阶段 F 实时 CTR 0.75 与最近类目加 0.25 分。

## 清理

```bash
docker rm -f luban634-app1 luban634-app2 luban634-redis
docker network rm luban634-net
docker rmi luban634-app:1.0
rm -rf .build
# 远程机器上同理，另外删 /root/luban634；公共基础镜像 golang:1.27.1-bookworm、redis:7-alpine 保留
```

## 说明

- 哪些数字会漂：阶段 A 的 `PTTL` 剩余毫秒数、实时特征里的分钟号（日志中是 29959108 / 29959109），以及非原子并发下 `explore` 放行数量（并发竞争，随机落在 100–200 之间，但一定远大于配额 10）。其余数字（200 次请求 10 次、5.0%、0.156 秒 / 0.176 秒等）在相同参数下可复现。
- 阶段 B 为在 1 核远程机器上避免正常请求被 150 毫秒超时误判为降级，临时把 `REDIS_TIMEOUT_MS` 放宽到 500 毫秒；阶段 D 使用默认 150 毫秒超时。
- 代码里 `-seed` 会清空并重写 `rec:*` 键，仅用于演示；生产开启持久化与主从，不要把演示参数带上线。