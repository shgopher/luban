# 7.9 资源限制与 QoS · 两层演示

对应正文：[7.9 资源限制与 QoS](../../../../v2/L0-运行时底座/7-容器编排/7.9-资源限制与QoS.md)

## 原理版：Go 走五笔账

跑法：

```bash
cd principle
go vet ./... && go run .
```

真实输出（本机 Go 1.27.1/darwin 与远程 Ubuntu 24.04.1/Go 1.24.5/linux 逐字一致，sha1 `1fbcda11f55b093ae481a74f7d3c789e0ff7c0f3`，保存在 `raw/principle.txt`）：

```text
账1 QOS
  none          → BestEffort
  req-only      → Burstable
  lim-only      → Guaranteed
  equal         → Guaranteed
  half-auto     → Burstable
账2 CGROUP requests.cpu=250m → cpu.shares=256; 不写 → cpu.shares=1024
账2 CGROUP limits.cpu=500m → cfs_quota_us=50000, cfs_period_us=100000
账2 CGROUP limits.memory=128Mi=134217728 vs 128M=128000000, 差=4.86%
账3 EVICT batch(BestEffort,超9.0倍) → api(Burstable,超3.0倍) → cache(Burstable,超1.5倍) → pay(Guaranteed,超0.0倍)
账4 THROTTLE cpu=50m 预算=5ms/100ms 30ms 的活→6 周期(600ms)
账4 THROTTLE cpu=100m 预算=10ms/100ms 30ms 的活→3 周期(300ms)
账5 ADMIT LimitRange defaultRequest=200m → 未声明 Pod 的 requests.cpu=200m，QoS=Burstable
账5 QUOTA used=900m + new=200m → 1100m > 1000m，拒绝
```

五笔账分别对应：四组合与自动补 `requests`、YAML→cgroup 换算、驱逐排序、CFS 周期节流、两道闸的准入。程序不连集群，去掉 K8s 也能独立跑。换算采用 cgroup v1 公式；生产版节点是 cgroup v2，文件名不同、语义一致。

## 生产版：远程 Ubuntu + Docker + kind 真集群

环境：Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / Docker 29.10.2 / kind v0.26.0 / K8s v1.31.0 / kubectl v1.31.0 / cgroup v2。远程验证目录 `/root/luban79-verify-20261215/`，其中 `bin/kubectl`、`manifests/`、`production/run.sh`，复用已有的 kind 集群 `d78`（两个节点）。

跑法：

```bash
L79_ROOT=/root/luban79-verify-20261215 L79_CTX=kind-d78 ./run.sh
```

脚本只创建三个自建命名空间 `l79-qos`、`l79-limit`、`l79-quota` 及其中对象；不删除、不修改任何既有对象。完整真实回显在 `raw/remote-production.txt`（sha1 `1dc98606374b0007da8bd4e211cf1545420c7fb5`）。关键判据：

```text
QOS: guaranteed=Guaranteed burstable=Burstable besteffort=BestEffort memlimit=Burstable throttle=Burstable
CGROUP-V2: cpu.weight=4/2/1，cpu.max=10000 100000（100m）、5000 100000（50m）
MEMORY: memory.max=67108864（64Mi）/33554432（32Mi）/max（无上限）
CPU-THROTTLE: nr_periods=7706 nr_throttled=6053 throttled_usec=258327696；cpu.max=5000 100000
MEMORY-OOM: reason=OOMKilled exitCode=137（写 /dev/shm/hog 撑爆页缓存）
LIMITRANGE: 空 Pod 补成 200m/256Mi 申请 + 500m/512Mi 上限 → Burstable
LIMIT-REJECT: maximum cpu usage per Container is 1, but limit is 2
QUOTA: used requests.cpu=50m / hard 100m
QUOTA-REJECT: exceeded quota: compute, requested: requests.cpu=80m, used: requests.cpu=50m, limited: requests.cpu=100m
KUBELET-EVICTION: 本 kind 集群把三个磁盘阈值设为 0%，不是上游默认值
```

三条失败路径：CPU 节流（P99 尖刺的来源）、写页缓存触发 OOMKilled、两道闸的准入拒绝（各有真实回显与修法）。可退口径：脚本不删任何既有对象；要清空三个测试命名空间，须逐项确认后再执行 `kubectl delete ns l79-qos l79-limit l79-quota`。

浮动说明：Pod UID、cgroup 目录后缀、`nr_periods`/`nr_throttled` 的累计值随运行时长变化，不复现逐字值；`qosClass`、`cpu.weight`、`cpu.max`、`memory.max`、拒绝原因这些判据稳定。原理版的配额账（900m+200m>1000m）与生产版真实配额（50m+80m>100m）是两组数据，正文已明写。独占 CPU 核需要 ≥2 可分配核和 kubelet 静态 CPU 管理器，本次单核集群未验证，正文标了缺什么条件。
