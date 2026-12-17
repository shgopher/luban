# 57.3 冗余系数：原理版算节点数 + Nginx 生产版故障实测

对应书稿：[57.3 冗余系数](../../../v2/L5-工程效能/57-容量与成本治理/57.3-冗余系数.md)。

## 目录

- `principle/main.go` —— 原理版（40 行，只依赖标准库）：给峰值 9000 QPS、单节点 1200 QPS、3 AZ，计算 N / N+1 / N+2 / 3AZ / 3AZ+N+1 的节点数、冗余系数，以及挂 1 台、挂 1 个 AZ 后能否扛住峰值。
- `production/backend/main.go` —— 后端服务：返回 `node=<名字> az=<区>`；用最近 1 秒的滑动窗口限流，超过 `-limit 20` 返回 HTTP 503 `overloaded`。
- `production/loadgen/main.go` —— 负载发生器：每轮在 1 秒内发 150 个请求，共 6 轮，轮间冷却 1.1 秒，统计状态码、200 的节点分布与 503 溢出节点。
- `production/gen-nginx-conf.sh` —— 按“每 AZ 节点数”生成 `nginx.conf`（如 `5 4 4` 生成 13 台配置）。
- `production/Dockerfile` —— `FROM scratch` 装静态后端二进制，镜像 `luban573-backend:1.0`。
- `production/nginx-13.conf` —— 本轮 13 台（5/4/4）配置留档。
- `production/run-scenarios.sh` —— 依次跑基线、挂 1 台、挂 1 个 AZ、失败路径 1、失败路径 2、恢复可退全部场景。
- `raw/` —— 本轮真实回显：`principle.txt`、`production-env.txt`、`production-scenarios.txt`、`production-cleanup.txt`。

## 实测环境（优先远程 Ubuntu Docker，验证后清理）

| 阶段 | 环境 | 结果 |
|---|---|---|
| 原理版 | 远程 Ubuntu 服务器（Linux 6.8.0-48-generic），Docker 29.10.2，`golang:1.27.1-bookworm`（Go 1.27.1 linux/amd64） | 通过；`gofmt -l` 无输出，回显见 `raw/principle.txt` |
| 生产版 | 同上远程服务器 Docker：`nginx:1.27-alpine`（`nginx -v` 为 `nginx/1.27.5`）+ 13 个 `luban573-backend:1.0`（宿主机 Go 1.24.5 编译的静态二进制，`FROM scratch`）+ `loadgen` | 通过；六组场景回显见 `raw/production-scenarios.txt` |
| 清理 | 远程删除本轮 14 个容器、网络 `luban573-net`、镜像 `luban573-backend:1.0`、目录 `/root/luban573` | 见 `raw/production-cleanup.txt`；既有公共镜像与其它容器未删除 |

生产版使用另一组**等比缩小**的数据：原理版峰值 9000 QPS / 单节点 1200 QPS，同除以 60 得到 150 QPS / 单节点 20 QPS；比值相同，节点数完全一致（N=8、N+1=9、3AZ=12、3AZ+N+1=13）。

## 原理版：怎么跑

```bash
docker run --rm -v "$PWD:/w" -w /w golang:1.27.1-bookworm \
  sh -c 'go version; /usr/local/go/bin/gofmt -l principle/main.go; go run principle/main.go'
```

本轮真实输出（`raw/principle.txt`）：

```text
go version go1.27.1 linux/amd64
gofmt:[]
峰值 9000 QPS，单节点 1200 QPS，刚好够用 N=8 台

配置        冗余系数      节点     挂1台后     挂1AZ后
N         1.000     8      过载       过载
N+1       1.125     9      能扛       过载
N+2       1.250     10     能扛       过载
3AZ       1.500     12     能扛       能扛
3AZ+N+1   1.625     13     能扛       能扛
```

## 生产版：怎么跑

在远程 Ubuntu 服务器上执行（容器与配置均用 `luban573-` 前缀）：

```bash
# 1. 编译静态后端与负载发生器，构建空镜像
cd production
CGO_ENABLED=0 go build -o backend/backend backend/main.go
go build -o loadgen/loadgen loadgen/main.go
docker build -t luban573-backend:1.0 -f Dockerfile .

# 2. 建网络，起 13 个后端（A 区 a1-a5，B 区 b1-b4，C 区 c1-c4）
docker network create luban573-net
for az in a b c; do
  case $az in a) n=5;; b) n=4;; c) n=4;; esac
  for i in $(seq 1 $n); do
    docker run -d --name luban573-$az$i --network luban573-net --memory 32m \
      luban573-backend:1.0 -addr :8080 -name $az$i -az $az -limit 20
  done
done

# 3. 生成 13 台 Nginx 配置并启动入口（宿主机 18173 → 容器 80）
sh gen-nginx-conf.sh 5 4 4 > nginx.conf
docker run -d --name luban573-nginx --network luban573-net --memory 64m \
  -p 18173:80 -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine

# 4. 跑全部场景（基线 → 挂 1 台 → 挂 1 AZ → 失败路径 1 → 失败路径 2 → 恢复）
sh run-scenarios.sh | tee raw/production-scenarios.txt

# 5. 清理（本次验证后已执行，回显见 raw/production-cleanup.txt）
docker rm -f $(docker ps -aq --filter name=luban573-)
docker network rm luban573-net
docker rmi luban573-backend:1.0
```

### 本轮实测结果（`raw/production-scenarios.txt`）

| 场景 | 拓扑与操作 | 状态码回显 | 读数 |
|---|---|---|---|
| S1 基线 | 13 台（5/4/4）全活 | `200=900` | 13 台每台 69–70 个 |
| S2 挂 1 台 | 13 台配置，`docker stop b1` | `200=900` | 12 台每台 74–76 个 |
| S3 挂 1 个 AZ | 13 台配置，停 AZ-A 的 5 台 | `200=900` | 剩 8 台，8×20=160 ≥ 150 |
| 失败路径 1 | 只做 N+1 不做 AZ：9 台（3/3/3），停 AZ-A | `200=720  503=180` | 剩 6 台，6×20=120 < 150，丢 20% |
| 失败路径 2a | 只做 3AZ：12 台（4/4/4），停 AZ-A | `200=900` | 剩 8 台，8×20=160 ≥ 150 |
| 失败路径 2b | 在 2a 基础上再停 b1 | `200=840  503=60` | 剩 7 台，7×20=140 < 150，丢 6.7% |
| 可退 | 恢复 13 台配置与节点，重新压测 | `200=900` | 回到全绿，13 台分担 |

### 会漂的数与不会漂的数

- **不漂**：状态码计数与节点数（900/720/840、503=180/60）由“每轮 150 个请求 + 后端每节点每轮上限 20 + 轮间 1.1 秒冷却”决定；单节点分布固定为满额 120 个/6 轮。
- **会漂**：轮询起始位置导致各节点分担数有 ±1 的差别（如 S1 的 70/69 分布）；共享服务器 CPU 负载高时整轮耗时会变长，但只要轮间冷却 ≥1 秒，限流窗口不会跨轮叠加。

## 与书稿数字的对应

- 原理版：峰值 9000 QPS、单节点 1200 QPS、3 AZ；N=8、N+1=9、N+2=10、3AZ=12、3AZ+N+1=13；系数 1.000/1.125/1.250/1.500/1.625。
- 生产版：峰值 150 QPS、单节点 20 QPS（原理版 ÷60）；失败路径 1 容量 120 < 150（缺 20%）对应 180 个 503；失败路径 2b 容量 140 < 150（缺 6.7%）对应 60 个 503。