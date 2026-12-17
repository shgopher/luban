# 57.4-finops-practice：FinOps 实践（单位经济与三把刀）

对应节：[57.4 FinOps 实践](../../../v2/L5-工程效能/57-容量与成本治理/57.4-FinOps实践.md)。

两件交付物都在：原理版回答「单位成本怎么算、三把刀为什么不能相加」，生产版回答「怎么用真实容器的资源统计做一次可验、可退的 rightsizing」。

## 跑法

环境：远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic，1 核 2G）+ Docker 29.10.2 + 镜像 `golang:1.27.1-bookworm`（Go 1.27.1）。三个程序都只用标准库，无需 `go mod`。

```bash
# 原理版：一张月度账单 → 单位成本 + 顺序作用的三把刀
docker run --rm -v "$PWD/principle":/work -w /work golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'

# 生产版：先编一个模拟订单服务，再起一个被限了 512MiB / 1 核的容器
mkdir -p bin
docker run --rm -v "$PWD/production/app":/src:ro -v "$PWD/bin":/out -w /src golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go build -o /out/order-service main.go'
docker run -d --name luban574-app --memory=512m --memory-swap=512m --cpus=1 \
  -v "$PWD/bin":/app:ro golang:1.27.1-bookworm /app/order-service

# 采 3 个样本（docker stats 的真实 JSON）
rm -f production/raw/stats3.jsonl
for i in 1 2 3; do docker stats --no-stream --format '{{json .}}' luban574-app >> production/raw/stats3.jsonl; sleep 1; done

# 生产版分析器（先 dry-run，只出方案不动容器）
docker run --rm -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run production/main.go -stats production/raw/stats3.jsonl -dry-run'

# 人工确认后降到 128MiB / 0.5 核，再改回去（可退）
docker update --memory=128m --memory-swap=128m --cpus=0.5 luban574-app
docker inspect --format 'Memory={{.HostConfig.Memory}} NanoCpus={{.HostConfig.NanoCpus}} Status={{.State.Status}} RestartCount={{.RestartCount}}' luban574-app
docker update --memory=512m --memory-swap=512m --cpus=1 luban574-app

# 清理
docker rm -f luban574-app
```

## 真实输出

完整回显见 `raw/00-principle.txt`、`raw/02-analyzer.txt`、`raw/03-update-rollback.txt`。关键几行：

```
# 原理版 principle/main.go
月成本 270000 元，月订单 500000 → 单位成本 0.540 元/单
rightsizing（降配）        基数    120000 → 省    36000 → 剩    84000
承诺折扣（RI/SP）            基数     84000 → 省    33600 → 剩    50400
闲置回收                   基数     50400 → 省     2520 → 剩    47880
存储分层                   基数     60000 → 省    30000 → 剩    30000
日志采样与保留期               基数     20000 → 省     8000 → 剩    12000
按顺序作用（正确）：省 110120 元（40.8%），优化后单位成本 0.320 元/单
把比例直接相加（错误）：省 128000 元（47.4%）—— 高估了 17880 元

# 生产版 analyzer -dry-run（stats3.jsonl）
luban574-app：3 个样本，内存峰值 49.4 MiB / 上限 512 MiB，CPU 峰值 0.58% / 上限 1.00 核
推荐规格：内存 128 MiB（峰值 ×1.5 向上取整 64MiB），CPU 0.50 核（下限 0.50）
月成本：135.00 元 → 63.75 元，省 71.25 元（52.8%）
按 500000 单摊：每万单 2.70 元 → 1.28 元
护栏：单次降幅 52.8% ≤ 60.0% → PASS
dry-run：只出方案，未改动任何容器

# 在线降配与可退（docker update / docker inspect）
Memory=536870912 MemorySwap=536870912 NanoCpus=1000000000 Status=running RestartCount=0
luban574-app
Memory=134217728 MemorySwap=134217728 NanoCpus=500000000 Status=running RestartCount=0
luban574-app MemUsage=50.39MiB / 128MiB CPUPerc=0.68%
# 回滚后
Memory=536870912 MemorySwap=536870912 NanoCpus=1000000000 Status=running RestartCount=0
```

## 失败路径

```
# A 采样文件不存在（或容器名写错）
读统计失败：open production/raw/nope.jsonl: no such file or directory   (rc=1)
Error response from daemon: No such container: luban574-nope            (rc=1)

# B 空样本 / 内存采样为 0
REFUSED: 没有可用样本（0 条）                                            (rc=1)
REFUSED: 内存采样无效（峰值 0 B，上限 536870912 B）                      (rc=1)

# C 护栏拦截：把单次降幅上限调成 40%，52.8% 的方案被拒
REFUSED: 单次降配 52.8% 超过护栏 40.0%（-max-cut），需二次评审          (rc=1)
```

## 浮动说明

- 账单数字（270,000 元、500,000 单、各项比例 30%/40%/5%/50%/40%）是示例参数，不是任何公司的真实账单；换一组数据要重算。
- 生产版的单价 120 元/vCPU·月、30 元/GiB·月 是**示例单价**，不是云厂商报价；`-headroom 1.5`、`-min-cpu 0.5`、`-max-cut 60` 是演示用的护栏参数，需按自身业务校准。
- `docker stats` 的 CPUPerc / MemUsage 是采样时刻的瞬时值，所以 CPU 峰值（约 0.5%–0.7%）每次会有小幅波动；生产上应换成长期（如 14 天 P95）监控数据再算。
- 该模拟服务不是业务代码，只是给 `docker stats` 提供真实可测的资源占用（48MiB 常驻内存 + 少量周期 CPU）。