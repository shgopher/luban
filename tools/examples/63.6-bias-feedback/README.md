# 63.6 偏差与反馈回路 · 示例区

对应书稿：[63.6 偏差与反馈回路：位置偏置、反馈回路、多样性](../../../v2/L4-组件与技术/63-推荐系统/63.6-偏差与反馈回路.md)

本目录有两层演示，使用同一组输入（物品 A 真实 CTR 10%、B 真实 CTR 5%；位置系数第 1 位 1.0、第 2 位 0.3；每轮 10,000 次曝光，排第一拿 8,000、排第二拿 2,000；初始排序 B 第一、A 第二）：

- `principle/main.go`：纯 Go 标准库（Go 1.27.1，82 行），用期望值模拟 3 种策略 × 5 轮：纯日志 CTR、5% 探索不校正、5% 探索 + IPS。
- `prod/`：真实 Redis 7.4.12 计数 + Go（`github.com/redis/go-redis/v9 v9.21.0`）排序批处理，演示正常 IPS、失败路径（`IPS=0`、`POS2_WEIGHT=0`、Redis 不可用 fail-open）和回退。
- `raw/`：远程实跑的原始回显（含环境信息与清理记录）。

## 环境说明

- 优先远程 Ubuntu 24.04.1 LTS（`Linux 6.8.0-48-generic x86_64`，1 vCPU / 1968 MB）/ Docker 29.10.2；环境回显见 `raw/01-env-remote.txt`。
- 原理版：远程 Docker 镜像 `golang:1.27.1-bookworm`（Go 1.27.1）跑 `gofmt -l . && go vet ./... && go run .`，输出见 `raw/00-principle-remote.txt`。
- 生产版：远程 Docker 同一 Go 镜像 + `redis:7-alpine@sha256:7f7d30b7fdd09467bac58198a1f166dd69789d348d4fe859cccb20e0cf287fbe`（`redis-server v=7.4.12`）。远程 1 核负载高（load 20+，其他任务也在编译），`go vet ./...` 编译 16 分钟未结束，因此源码级 `gofmt -l .`（无输出）与 `go vet ./...`（通过）在本地同镜像 `golang:1.27.1-bookworm` 完成，再交叉编译 `linux/amd64` 静态二进制上传远程容器，连远程 Redis 7.4.12 按同一组环境变量运行；二进制在验证后已删除、不入库。
- 验证过程只创建 `luban636-net` 网络、`luban636-redis` / `luban636-build` 容器和 `/root/luban636-20261218/` 目录，结束后全部清理（`raw/09-cleanup-remote.txt`），未触碰服务器上既有容器与数据。

## 原理版跑法

```bash
cd principle
docker run --rm -v "$PWD":/src -w /src -e GOCACHE=/src/.gocache \
  golang:1.27.1-bookworm sh -c 'gofmt -l . && go vet ./... && go run .'
```

真实输出（`raw/00-principle-remote.txt`）：

```text
=== 原理版：2 个物品，5 轮，每轮 10,000 次曝光（期望值）===
真实 CTR：A=10%，B=5%；位置系数：第 1 位 1.00，第 2 位 0.30
初始排序：B 第一，A 第二

--- 策略 1：纯按日志 CTR 排序（无探索，无 IPS） ---
第 1 轮：排序 B>A；累计曝光 A=2000 B=8000；估计 CTR A=3.00% B=5.00%
第 2 轮：排序 B>A；累计曝光 A=4000 B=16000；估计 CTR A=3.00% B=5.00%
第 3 轮：排序 B>A；累计曝光 A=6000 B=24000；估计 CTR A=3.00% B=5.00%
第 4 轮：排序 B>A；累计曝光 A=8000 B=32000；估计 CTR A=3.00% B=5.00%
第 5 轮：排序 B>A；累计曝光 A=10000 B=40000；估计 CTR A=3.00% B=5.00%
5 轮结束：A 曝光 10000（20.0%），B 曝光 40000（80.0%）

--- 策略 2：5% 探索流量，但按原始 CTR 排序（不做 IPS） ---
第 1 轮：排序 B>A；累计曝光 A=2300 B=7700；估计 CTR A=4.22% B=4.95%
第 2 轮：排序 B>A；累计曝光 A=4600 B=15400；估计 CTR A=4.22% B=4.95%
第 3 轮：排序 B>A；累计曝光 A=6900 B=23100；估计 CTR A=4.22% B=4.95%
第 4 轮：排序 B>A；累计曝光 A=9200 B=30800；估计 CTR A=4.22% B=4.95%
第 5 轮：排序 B>A；累计曝光 A=11500 B=38500；估计 CTR A=4.22% B=4.95%
5 轮结束：A 曝光 11500（23.0%），B 曝光 38500（77.0%）

--- 策略 3：5% 探索流量 + IPS 校正 ---
第 1 轮：排序 B>A；累计曝光 A=2300 B=7700；估计 CTR A=10.00% B=5.00%
第 2 轮：排序 A>B；累计曝光 A=10000 B=10000；估计 CTR A=10.00% B=5.00%
第 3 轮：排序 A>B；累计曝光 A=17700 B=12300；估计 CTR A=10.00% B=5.00%
第 4 轮：排序 A>B；累计曝光 A=25400 B=14600；估计 CTR A=10.00% B=5.00%
第 5 轮：排序 A>B；累计曝光 A=33100 B=16900；估计 CTR A=10.00% B=5.00%
5 轮结束：A 曝光 33100（66.2%），B 曝光 16900（33.8%）
```

## 生产版跑法

```bash
docker network create luban636-net
docker run -d --name luban636-redis --network luban636-net --network-alias redis \
  redis:7-alpine@sha256:7f7d30b7fdd09467bac58198a1f166dd69789d348d4fe859cccb20e0cf287fbe \
  redis-server --save "" --appendonly no
docker exec luban636-redis redis-server --version

cd prod
docker run --rm --network luban636-net -v "$PWD":/app -w /app \
  -v "$HOME/go":/go -e REDIS_ADDR=redis:6379 \
  -e IPS=1 -e EXPLORE=0.05 -e POS2_WEIGHT=0.3 -e RESET=1 \
  golang:1.27.1-bookworm sh -c 'go mod download && go build -o rank . && ./rank'
```

正常输出（`raw/03-prod-normal.txt`）：

```text
配置：IPS=true EXPLORE=0.05 POS2_WEIGHT=0.30 PREFIX=luban636
第 1 轮：排序 B>A；累计曝光 A=2300 B=7700；估计 CTR A=10.00% B=5.00%
第 2 轮：排序 A>B；累计曝光 A=10000 B=10000；估计 CTR A=10.00% B=5.00%
第 3 轮：排序 A>B；累计曝光 A=17700 B=12300；估计 CTR A=10.00% B=5.00%
第 4 轮：排序 A>B；累计曝光 A=25400 B=14600；估计 CTR A=10.00% B=5.00%
第 5 轮：排序 A>B；累计曝光 A=33100 B=16900；估计 CTR A=10.00% B=5.00%
最终：A 曝光 33100（66.2%），B 曝光 16900（33.8%）
Redis 回读：A imp1=30800 imp2=2300 clk1=3080.0 clk2=69.0；B imp1=9200 imp2=7700 clk1=460.0 clk2=115.5
护栏：单一物品曝光占比 66.2%（上限 70%）→ PASS
EXIT=0
```

Redis 回读（`raw/08-redis-keys.txt`）：

```text
=== HGETALL luban636:stat:A ===
imp1
30800
clk1
3080
imp2
2300
clk2
69
=== HGETALL luban636:stat:B ===
imp1
9200
clk1
460
imp2
7700
clk2
115.5
```

失败路径与回退：

| 文件 | 命令差异 | 真实结果 |
|---|---|---|
| `raw/04-prod-ips-off.txt` | `-e IPS=0` | 5 轮 B 始终第一，A 曝光 11500（23.0%）/ B 38500（77.0%），估计 CTR A=4.22% B=4.95%，护栏 77.0% > 70% → ALERT，程序退出码 2 |
| `raw/05-prod-bad-weight.txt` | `-e POS2_WEIGHT=0` | 启动前拦截：`[ERROR] POS2_WEIGHT=0.00 不在 [0.05, 1.00] 内…拒绝启动`，退出码 1 |
| `raw/06-prod-redis-down.txt` | `-e REDIS_ADDR=127.0.0.1:16399` | go-redis 连接池 4 条 `failed to dial after 5 attempts: connection refused` 日志；`[WARN] redis ping … 失败`；`[FAIL-OPEN]` 降级 50% 随机换序，期望曝光 A=25000（50.0%）/ B=25000（50.0%）；`[ALERT] 已记录降级事件 redis_unavailable`，退出码 0 |
| `raw/07-prod-rollback.txt` | `redis-cli DEL` 后以 `IPS=1 EXPLORE=0.05 POS2_WEIGHT=0.3 RESET=1` 重跑 | `DEL` 返回 2；重跑恢复 A 33100（66.2%）、护栏 PASS、退出码 0 |

清理：

```bash
docker rm -f luban636-redis
docker network rm luban636-net
```

## 会漂的数

- `raw/06-prod-redis-down.txt` 中 go-redis 连接池日志带时间戳，每次运行时间不同；重试次数、报错文本和最终降级数字不变。
- 其余输出为期望值计算，不依赖随机数，同输入每次逐字一致。