# 12.1 资源调度的目标与抽象：示例区

对应正文：[12.1 资源调度的目标与抽象](../../v2/L0-运行时底座/12-集群资源调度/12.1-资源调度的目标与抽象.md)。

## 环境

- 本机：Go 1.27.1，darwin/arm64。
- 远程：Ubuntu 24.04.1，Go 1.24.5 linux/amd64，Docker 29.10.2，cgroup v2（`systemd` driver）。
- 远程地址由用户临时提供；示例只依赖命令与版本，不依赖机器名。

## 目录

- `principle/main.go`：可独立跑的原理版。节点是 CPU/内存/GPU 向量，任务是请求向量；三种策略（`arrival` / `shape` / `fair`）输出落点、失败原因与汇总账。
- `principle/raw-local.txt`、`principle/raw-remote.txt`：本机与远程的逐字输出，SHA-1 均为 `fe6fc7fb7d96b97127eb58681e78bffe84b8cda9`。
- `prod/run.sh`、`prod/oom.go`、`prod/cpuburn.go`：生产版验收脚本与两个真实负载。
- `prod/raw-remote.txt`：远程完整回显。
- `raw.txt`：把上面两份原始回显汇总成一份。

## 跑法

原理版：

```bash
cd tools/examples/12.1-resource-scheduling/principle
go run main.go
```

远程复跑（需要能 SSH 到同一台机器；换机器时改地址即可）：

```bash
ssh root@189.24.91.75 'mkdir -p /root/luban-lab/12.1-resource-scheduling/principle'
scp main.go root@189.24.91.75:/root/luban-lab/12.1-resource-scheduling/principle/main.go
ssh root@189.24.91.75 'cd /root/luban-lab/12.1-resource-scheduling/principle && go run main.go'
```

生产版（在远程执行；脚本只创建、读取并停止容器，不删除任何容器、镜像或文件）：

```bash
ssh root@189.24.91.75 'mkdir -p /root/luban-lab/12.1-resource-scheduling/prod'
scp oom.go cpuburn.go run.sh root@189.24.91.75:/root/luban-lab/12.1-resource-scheduling/prod/
ssh root@189.24.91.75 'bash /root/luban-lab/12.1-resource-scheduling/prod/run.sh'
```

重复跑时把 `run.sh` 里的容器名后缀改掉；脚本不会清理旧容器，现场会保留供核对。

## 真实输出摘要

原理版关键账（两端逐字一致）：

```text
mode=arrival placed=5/6 cpu=6500/12000m util=54.2% tenantA=6000m tenantB=500m violation=1 maxDelay=0
  B1 -> PENDING reason=gpu-node-cpu-short
mode=shape   placed=6/6 cpu=8000/12000m util=66.7% tenantA=6000m tenantB=2000m violation=0 maxDelay=3
mode=fair    placed=5/6 cpu=5000/12000m util=41.7% tenantA=3000m tenantB=2000m violation=0 maxDelay=3
  A4 -> PENDING reason=no-eligible-node
```

生产版关键账（远程真实回显）：

```text
capacity cpu=1000m mem=1968MiB
reserved cpu=100m mem=168MiB
allocatable cpu=900m mem=1800MiB
request(memory.low)=134217728 limit(memory.max)=268435456 quota(nanoCpus)=500000000
cgroup cpu.max=50000 100000
cgroup memory.max=268435456
cgroup memory.low=134217728
ADMISSION_DENY req_cpu=1200m alloc_cpu=900m reason=request-exceeds-allocatable
guard_exit=2
docker: Error response from daemon: Requested CPUs are not available - requested 1, available: 0
constraint_exit=125
oom_exit=137
nr_periods 46
nr_throttled 43
```

## 浮动说明

- 容器 ID、`docker ps` 里的相对时间、`usage_usec` / `throttled_usec` 会随机器状态变化；正文只把它们当「限流确实发生」的证据，不拿来做跨机器对拍。
- `capacity` 与 `allocatable` 是这台远程机的真实数值；换机器后按脚本里的 `nproc` 与 `free -m` 重新算，不要照抄。
- 生产版用 Docker + cgroup v2 验证资源抽象与运行时边界，没有安装 Kubernetes 调度器；正文明确写了这个边界。

## 边界

- 原理版故意让 `arrival` 策略漏检 `avoidGPU`，用来展示约束漏检的代价；这不是推荐配置。
- `memory.low` 是软预留，不等于 Kubernetes 的 `requests` 全语义；这里只演示「请求先占位、上限再兜底」这条共同机制。
