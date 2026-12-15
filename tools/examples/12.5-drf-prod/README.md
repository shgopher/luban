# 12.5-drf-prod：把 DRF 份额写成 Linux cgroup v2 硬限

[12.5-公平调度算法](../../../v2/L0-运行时底座/12-集群资源调度/12.5-公平调度算法.md) 的生产版配套代码。原理版在 `../12.5-drf/`，可以只在 macOS 上 `go run .`；这一层必须有 Linux cgroup v2 与 root，所以在本机跑不了，实测在远端完成。

## 实测环境

- 远端：Ubuntu 24.04.1 LTS / Linux 6.8.0-48-generic / 1 vCPU / 1.9 GiB / Go 1.24.5 / cgroup2fs；有 4 GiB swapfile，`vm.overcommit_memory=1`。
- 本机（只跑原理版）：macOS / Apple M1 / Go 1.27.1；没有 cgroup v2，生产版标「未验证 + 缺 Linux cgroup v2 与 root」。

## 跑法（远端，root）

先建父 cgroup，把可分配总量钉死为 1 核 / 512 MiB。注意 `cgroup.subtree_control` 一次只能写一个控制器。

```bash
mkdir -p /sys/fs/cgroup/luban125.slice
printf '100000 100000' > /sys/fs/cgroup/luban125.slice/cpu.max
printf '536870912' > /sys/fs/cgroup/luban125.slice/memory.max
echo +cpu > /sys/fs/cgroup/luban125.slice/cgroup.subtree_control
echo +memory >> /sys/fs/cgroup/luban125.slice/cgroup.subtree_control
mkdir -p /root/luban125-prod
# 把本目录的 go.mod / main.go / config.json / bad-config.json / root-unbounded.json 上传后：
cd /root/luban125-prod
go build -o drf-prod .
./drf-prod -config config.json                 # 正常：算份额 → 写 cgroup → worker 进 cgroup
./drf-prod -config root-unbounded.json          # 失败 1：容量没钉死，exit=2
./drf-prod -config bad-config.json              # 失败 2：单任务超过可分配量，exit=2
./drf-prod -config config.json -oom             # 失败 3：32 MiB 硬限 + swap=0 申请 48 MiB，exit=137
./drf-prod -config config.json -rollback        # 回退：写回 max，不删任何 cgroup 目录
```

完整真实回显见 [raw.txt](raw.txt)，共 80 行。

## 浮动说明

- `memory.current`、`usage_usec`、OOM 行里的 PID 每次都不同，只证明 worker 真的进入了 cgroup、真的被收费；正文不拿它们做判据。
- `memory.events` 是累计计数：本文两次 OOM 演示，第一次 `oom_kill 0→1`，第二次 `1→2`。判据是「本次 +1」与 `exit=137`，不是绝对数值。
- 远端有 swap，不把 `memory.swap.max` 钉成 0 时内核会换页而不 OOM；第一次实测就出现了「申请 48 MiB 没被杀」的假阴性，代码和正文都保留了这个坑。
- 份额计算、配额写入与回读是整数确定的，本机和远端逐字一致；只有 worker 的运行时计数会漂。

## 不做什么

程序只创建和写入 cgroup 文件，不删除任何目录、文件、容器或镜像；回退是把 `cpu.max` / `memory.max` / `memory.swap.max` 写回 `max`，保留目录作审计。
