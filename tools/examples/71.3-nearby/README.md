# 71.3-nearby：附近的人与距离计算

[71.3 附近的人与距离计算](../../../v2/L4-组件与技术/71-地理位置服务/71.3-附近的人与距离计算.md) 的配套代码。

```bash
cd tools/examples/71.3-nearby/code
go mod download
go run ./cmd/nearby      # 原理版：7 个位置槽跑完「算距离 → 剔人 → 排序」
go run ./cmd/dist        # 距离公式误差（haversine / 等距圆柱 / 纯经纬度 / s2，对椭球真值）
go run ./cmd/privacy     # 三角定位：分档与坐标抖动能换来多少隐私、吃掉多少召回
go run ./cmd/rank        # 排序抖动与翻页重复/丢失
go run ./cmd/writeamp    # 写放大：5 m 阈值、后台 30 s 口径、GEOADD 吞吐
go run ./cmd/redisstream # Redis GEO 规模实验（10k / 100k / 1M，单 key vs 20 城 key）
go run ./cmd/degrade     # 降级演练：Redis 不可达时返回上次快照
```

`privacy` / `rank` / `writeamp` / `redisstream` / `degrade` 需要 Redis：

```bash
docker run -d --rm --name redis713 -p 127.0.0.1:16393:6379 redis:8.10.2 \
  redis-server --port 6379 --save '' --appendonly no
```

`internal/geoform` 是公共换算（haversine、等距圆柱、纯经纬度差、s2 球面、Vincenty 反解与正解）；`raw/` 是原始输出。

## 环境与复跑

`raw/` 里的输出分两批，都是 2026-12-18 跑出来的，每个文件头部都印了 `GOOS/GOARCH / go 版本 / Redis 版本 / 日期`（程序自己打，不是手写）：

- **远程 Ubuntu 24.04 / 1 vCPU / Docker**：`nearby.txt`、`dist-errors.txt`、`redis-cli-copyable.txt`。这三件事要么是纯几何、要么只有几十条命令，1 vCPU 也够。
- **本地 Docker（Docker Desktop，容器 `linux/arm64`，宿主 8 核）**：`privacy-trilateration.txt`、`rank-jitter.txt`、`writeamp.txt`、`redis-scale.txt`、`redis-scale-repeat.txt`、`failpaths.txt`。原因是 `cmd/privacy` 在远程 1 vCPU 上跑了 21 分钟只推进 3 分钟 CPU（cgroup 限流约 14%），`cmd/redisstream` 的 100 万档 20 分钟才出一行——重计算必须换机器。

```bash
# 远程机器上的复跑方式（redis-cli 演示与纯几何）
docker run -d --rm --name redis713 -p 127.0.0.1:16393:6379 redis:8.10.2 \
  redis-server --port 6379 --save '' --appendonly no
docker run --rm --network host -v "$PWD":/work -w /work/code \
  -e GOPROXY=https://goproxy.cn,direct golang:1.27.1-bookworm \
  sh -c 'go run ./cmd/nearby && go run ./cmd/dist'

# 本地 Docker（Docker Desktop 上 --network host 能直连宿主的 127.0.0.1:16393）
docker run -d --rm --name redis713local -p 127.0.0.1:16393:6379 redis:8.10.2 \
  redis-server --port 6379 --save '' --appendonly no
docker run -d --name go713local --network host -v "$PWD":/work -w /work/code \
  -e GOPROXY=https://goproxy.cn,direct -e GOMODCACHE=/gomod -e GOCACHE=/gocache \
  golang:1.27.1-bookworm sleep infinity
docker exec go713local sh -c 'go run ./cmd/privacy > /work/raw/privacy-trilateration.txt'
```

两件事要说清：

1. **纯几何的数字与机器无关**（`dist` / `privacy` / `rank` 的面积、误差、重合率）。两条硬证据：`cmd/dist` 在远程 1 vCPU 与本地 8 核上各跑一遍，两个输出文件 md5 相同（`dd4afc18015940c563fd9c6f44c2974e`）；`cmd/privacy` 本轮在本地 Docker 的输出，与 2026-11-21 在 macOS arm64 那一轮 diff 无差异。
2. **时间类数字与机器强相关**（`rank` 的排序耗时、`redisstream` 的 P50/P99、`writeamp` 的 GEOADD 吞吐）。共享宿主机上的 **P99 尤其不可信**：`raw/redis-scale-repeat.txt` 是同一台机器连跑三轮的记录，100 万档的 P99 在 6,395–14,224 µs 之间跳，还会出现方向反转。正文只用 P50 与内存量做判据，P99 只作「必须自己在目标机器上量」的提醒。

`raw/failpaths.txt` 里的 OOM 与降级演练依赖容器名：`redis713local`（本地）与 `go713local`。`docker pause` 模拟的是网络分区（连接建得上、数据回不来），比 `docker stop` 更接近真实故障。
