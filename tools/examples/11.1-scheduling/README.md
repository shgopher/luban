# 11.1 示例区：进程、线程与调度

对应正文：[11.1 进程、线程与调度](../../v2/L0-运行时底座/11-操作系统与内核基础/11.1-进程-线程与调度.md)

本目录同时提供两层演示：

- `principle/main.go`：不依赖真实组件，手算 CFS 的 `vruntime` 折算与排序；
- `prod/`：在远程 Ubuntu 上用 cgroup v2 的 `cpu.max` 跑出真实的 CPU 节流与上下文切换。

两层不是同一份代码：原理版只回答「账本怎么动」，生产版回答「配额不足时机器上会看到什么」。

## 版本与前置

- 本机：Go 1.27.1 / darwin arm64。
- 远程：Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic，Go 1.24.5 linux/amd64，sysstat 12.6.1，cgroup2fs，1 个逻辑 CPU。
- 远程实验目录：`/root/luban-11.1-20261214/`。
- 远程 cgroup 子组：`/sys/fs/cgroup/luban111-probe2/`。脚本只创建/修改自己命名的子组，不删除任何既有内容。

## 原理版：本机与远程

在本仓库目录执行：

```bash
cd tools/examples/11.1-scheduling/principle
go run .
```

在远程同一份源码执行：

```bash
cd /root/luban-11.1-20261214/principle
go run .
```

两端输出逐字一致，sha1 都是 `7d04fbc90ce2d5e24b10e5800c0dba939859c10f`：

```text
step picked delta_vruntime_ns vruntime_A vruntime_B vruntime_C
1 A 1000000 1000000 0 0
2 B 500000 1000000 500000 0
3 C 2000000 1000000 500000 2000000
4 B 500000 1000000 1000000 2000000
5 A 1000000 2000000 1000000 2000000
6 B 500000 2000000 1500000 2000000
```

教学权重是 1024 / 2048 / 512，只为把手算摊开；真实内核按 nice 查权重表，程序不冒充内核表。

## 生产版：远程实测

在远程执行：

```bash
cd /root/luban-11.1-20261214/prod
go build -o spin spin.go
bash run.sh
```

关键回显：

```text
cpu.max=10000 100000
pid=2056760 workers=4
threads=8
nr_periods 10
nr_throttled 10
throttled_usec 823405
10:25:08        0   2056760      5.00     31.00  spin
10:25:09        0   2056760      5.00     34.00  spin
cat: /proc/sys/kernel/sched_min_granularity_ns: No such file or directory
taskset: failed to set pid 2056981's affinity: Invalid argument
cpu.max=max 100000
```

完整回显见 `prod/raw-remote.txt`，sha1 `7c93f8892353fb7a57ecc9413aa0a37ed3776372`。

会漂的字段：PID、时间戳、`usage_usec` / `user_usec` / `throttled_usec` 的具体数值、`cswch/s` 与 `nvcswch/s`。不漂的判据：`nr_throttled` 从 0 增长，且在这个 0.1 核实验里与 `nr_periods` 的增量相等；`cpu.max` 被恢复为 `max 100000`。

`threads=8` 而不是 4：程序里有 4 个锁到操作系统线程的忙循环 goroutine，Go 运行时另外创建了辅助线程。这里统计的是 `/proc/<pid>/task` 下的全部线程。

## 原始输出

`raw.txt` 汇总了原理版双端输出与生产版完整回显，便于复核正文里的每个数字。


## 本轮补充：进程生命周期、信号与 EEVDF 模型

对应正文新增小节「进程的一生与信号」「调度进阶：EEVDF、负载均衡与实时任务」。Docker 镜像 `golang:1.27.1-bookworm`，容器内核 `7.0.14-linuxkit`，架构 `aarch64`，`GO111MODULE=off`。

- `extra/life/main.go` + `run.sh`：fork/exit 后父进程先睡 3 秒、再 `Wait`，中间看僵尸 `STAT=Z`；捕获 `SIGTERM` 正常退出；忽略 `SIGTERM` 后只能 `SIGKILL`（退出码 137）；`setsid` 与孤儿进程的 `PPID/PGID/SID=1`。完整回显 `raw-life.txt`。PID 每次运行都变，判据是 `STAT=Z`、`term_exit=0`、`alive_after_TERM=yes`、`kill_exit=137`、`child_gone`。
- `extra/eevdf/main.go`：3 个任务权重 1024/2048/512 的 EEVDF 简化模型，回显 `raw-eevdf.txt`。合格条件简化为 `vruntime <= 三人平均`，在合格者中取 `vruntime + 1ms*1024/权重` 最小者；真实内核的 lag、唤醒插队与时间片调整没有建模，只用于解释「先合格、再看截止期」。
