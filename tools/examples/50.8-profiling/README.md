# 50.8-profiling：持续性能剖析（采样误差 / off-CPU / 版本差分）实验包

[50.8 持续性能剖析：采样误差、off-CPU、版本差分](../../../v2/L4-组件与技术/50-可观测性/50.8-持续性能剖析.md) 的配套代码、配置、真实输出。

环境：macOS arm64、Go 1.27.1、Docker 29.9.2、`grafana/pyroscope:1.11.0`、`github.com/grafana/pyroscope-go v1.2.4`，实测时间 2026-12-09。

| 目录 / 文件 | 是什么 | 验证状态 |
|---|---|---|
| `principle/sampling/main.go` | 原理层：采样误差、2σ 判据、蒙特卡洛验证 | ✅ `go run ./principle/sampling` |
| `principle/offcpu/main.go` | 原理层：CPU 不高但很慢，CPU profile vs block profile | ✅ `go run ./principle/offcpu`（产物 `.cache/offcpu-*.pprof`） |
| `service/main.go` | 生产层：结算服务 + Pyroscope SDK 装配、标签、版本、开关 | ✅ 实跑 + Pyroscope 1.11.0 采集 |
| `loadgen/main.go` | 恒定并发打流量 | ✅ 实跑 |
| `scripts/fetch_profile.py` | 从 Pyroscope 取合并 profile，存成标准 pprof | ✅ 实跑（connect + protobuf） |
| `scripts/run.sh` | 全流程：v1 → v2 → diff → 等待分析 | ✅ 实跑（约 6 分钟） |
| `scripts/failures.sh` | 四条失败路径 + 开销对比 | ✅ 实跑 |

## 依赖与本机跑法

```bash
cd tools/examples/50.8-profiling
export GOMODCACHE=$PWD/.cache/gomodcache GOCACHE=$PWD/.cache/gobuild

# 1) 起后端
docker run -d --rm --name luban508-pyro -p 4040:4040 grafana/pyroscope:1.11.0

# 2) 全流程（含 v1/v2 差分、等待分析、失败路径、开销）
bash scripts/run.sh

# 只跑 v1/v2 差分与等待分析（约 4 分钟）
bash scripts/run.sh core

# 只跑失败路径与开销（约 3 分钟，需要先跑过 core 或 full）
bash scripts/run.sh failure
```

`run.sh` 只按 9500 端口清理自己的进程，不会误杀同仓库其它示例。

## 关键结果（全部来自本机真实运行，原始文件在 `.cache/`）

### 1. 采样误差

100Hz × 30s = 3000 个样本，真实占比 10% 的函数 95% 置信区间 8.93%–11.07%；两个热点差 1 个百分点时，2 万次模拟里只能 89.2% 判对方向；差 2 个百分点是 99.2%。

| 采样时长 | 占比 10% 的函数最小可分辨差距（2σ） |
|---|---|
| 10s | ±2.7 个百分点 |
| 30s | ±1.5 个百分点 |
| 300s | ±0.5 个百分点 |

### 2. off-CPU

`principle/offcpu` 跑 10 秒、184 次请求：

- CPU profile：`Total samples = 2.93s (28.69%)`，排第一 `main.burnCPU`；等待完全不可见。
- block profile：`37.04s` 记在 `main.waitDownstream → runtime.chanrecv1`，与「184 次 × 200ms」对得上。

### 3. 持续剖析与版本差分

| 阶段 | 请求数 | 进程 CPU | 合并 profile |
|---|---|---|---|
| v1（65s，8 并发） | 242,981 | 183.1s | 124 KB（gzip 48 KB，约 11 KB/15s） |
| v2 `HOT=1`（65s，8 并发） | 163,041 | 261.1s | 163 KB（gzip 58 KB） |

差分（`pprof -top -diff_base=v1 v2`）抓到发布引入的热点：

```text
    13.13s  9.12% 22.55%     20.93s 14.53%  strings.(*Replacer).build
    -8.49s  5.89% 22.62%     -8.49s  5.89%  crypto/internal/fips140/sha256.blockSHA2
```

### 4. 等待（block profile）

同一个服务让每个请求等 200ms、跑 40 秒：block profile 总量 230.05s，其中 `runtime.chanrecv1` 109.99s 落在 `main.orderHandler`；同一窗口的 CPU profile 只有 960ms 样本、全是运行时噪声。全量 block profile 里 30s 属于 Pyroscope SDK 自己的上传队列（`-focus` 过滤后消失）。

### 5. 失败路径

| 路径 | 现象 |
|---|---|
| 后端不可达（`PYROSCOPE_ADDR` 指向死端口） | 业务请求仍成功；日志每 15s 刷上传失败 |
| `BLOCK_RATE=0` | 等 200ms × 数千次，block profile 0 样本（6 字节文件） |
| 查询 `version="v9"` | 返回 6 字节空 profile |
| block profile 全量采样 | SDK 自身阻塞占 13% 左右，需 `-focus` 或提高采样率 |

### 6. 开销

3 轮开/关交替，每轮 20 秒、8 并发：开启后每千请求 CPU 时间 0.68–0.70s，关闭 0.70–0.71s，差值 ±3% 以内、方向不稳定——与文档 1%–5% 的量级一致，但这套本机对比分辨不出更细的差别。

## 说明

- 请求数、CPU 秒、profile 字节数每次运行会漂 ±10% 左右；正文引用的是 2026-12-09 这次运行的数字。
- `.cache/` 是运行产物目录（已在 `.gitignore`），原始 pprof、日志都在里面。
- Pyroscope 单机默认把数据存在容器内；`docker rm -f luban508-pyro` 即清空。
