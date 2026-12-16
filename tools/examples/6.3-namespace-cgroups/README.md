# 6.3 namespace 与 cgroups · 示例区

对应节：[6.3 namespace 与 cgroups：视野隔离、额度限制](../../../v2/L0-运行时底座/6-容器技术/6.3-namespace与cgroups.md)

## 环境钉死

远程 Ubuntu 24.04.1 LTS x86_64、内核 `6.8.0-48-generic`、Docker 29.10.2、Go 1.24.5、cgroup v2（`stat -fc %T /sys/fs/cgroup/` = `cgroup2fs`，controllers = `cpuset cpu io memory hugetlb pids rdma misc`）。基础镜像 `alpine:3.20`，digest `sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc`。

本次验证只创建 `/root/luban63-20261216/` 目录与 `luban63-*` 临时容器（全部 `--rm`），未删改远程任何既有内容。

## 原理版（`principle/`）

两段程序分别演示「视野」和「额度」，互不依赖：

- `uts/main.go`：`unshare(CLONE_NEWUTS)` + `sethostname`，证明进程看到的 hostname 换了、外层没换。需要 Linux + `CAP_SYS_ADMIN`，远程 root 直接跑：`cd principle && go run uts/main.go`。
- `quota/main.go`：读当前进程的 `/proc/self/cgroup` 与对应 `memory.max`/`cpu.max`，换成 MiB 与核数。不需要特权。宿主上读到 `max`/`max 100000`；把二进制挂进 `--cpus=0.5 --memory=256m` 容器读到 `268435456`/`50000 100000`。

```bash
cd tools/examples/6.3-namespace-cgroups
CGO_ENABLED=0 go build -o principle/quota-bin principle/quota/main.go
# 宿主上
./principle/quota-bin
# 容器内（远程）
docker run --rm --cpus=0.5 --memory=256m -v $PWD/principle:/work:ro alpine:3.20 /work/quota-bin
```

`oom/main.go` 是生产版失败路径用：不断分配 1 MiB 并逐页写入，在 `--memory=16m` 容器里触发 cgroup OOM Kill（`oomkilled=true exit=137`）。

## 生产版（`raw/remote-docker-ubuntu.txt`）

一键复跑：把本目录上传到远程 `/root/luban63-20261216/`，`bash run-remote.sh`。有效结论段落：

- `L7-L10`：环境（内核/Docker/Go/cgroup v2）。
- `L12-L17`：`uts` 视野切换，inode `4026531838` → `4026533571`。
- `L25-L31`：quota 程序宿主 `max` vs 容器 `268435456`/`50000 100000`。
- `L34-L38`：`/proc` 说谎（MemTotal 2015368 kB vs 256 MiB）。
- `L41-L52`：namespace inode——A/B 容器各不相同、`--network container:` 共享 netns、`--net=host` 共用宿主。
- `L55-L70`：CPU 节流 `nr_periods 8→48`、`nr_throttled 0→9`、`throttled_usec 0→537081`。
- `L73-L76`：`mkdir` 建 cgroup，`cpu.max` 默认 `max 100000` → 写入 `20000 100000`。
- `L79-L102`：OOM——32 MiB 跑到 `allocated_MiB=61` 退出 137；16 MiB 时 `oomkilled=true exit=137`、`memory.max=16777216`。

原脚本第一次跑到 OOM 段时，因远程宿主仅 2 GB、Go 编译叠加容器内存压力被中断（exit 137/SIGTERM）；随后用本地已编译的静态二进制分两次单独补跑，OOM 证据取自补跑回显。排错过程如实保留在正文与 raw 中，结论只引用有效段落。

## 浮动说明

- `MemTotal`、`nproc`、namespace inode、宿主 PID、CPU 周期计数都与宿主配置和运行时刻有关，换机器数字会变；`memory.max`/`cpu.max` 由 `--memory`/`--cpus` 精确决定，不会漂。
- 这台远程宿主只有 1 个逻辑核，所以 `nproc=1`；在 8 核宿主上同一条命令会读到 8——这正是「`/proc` 说谎」的方向性错误，正文只引用本机实测值。
- OOM 时 `allocated_MiB` 能到多少取决于 Go runtime 的分配节奏与宿主机压力，不写死为结论；稳定可复现的是 `oomkilled=true` 与 `memory.max` 的值。
