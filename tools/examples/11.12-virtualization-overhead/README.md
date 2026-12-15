# 11.12 虚拟化开销：可复跑实验

本目录是 11.12 节的全部实测来源。`main.go` 是原理版（纯 Go 整数账）；`capture.sh` 是生产版采集脚本（远程 Ubuntu 24.04.1 KVM 客户机 + Docker cgroup v2）；`busy.go` 与 `alloc.go` 是生产版用到的两个最小 Go 程序；`raw.txt` 与 `local-principle.txt` / `remote-principle.txt` 保存原始回显。

## 环境

| 端 | 系统 | Go | 其它 |
|---|---|---|---|
| 本机 | macOS（darwin/arm64） | go1.27.1 | — |
| 远程 | Ubuntu 24.04.1 LTS（linux/amd64，内核 6.8.0-48-generic） | go1.24.5 | systemd-detect-virt=kvm，AMD EPYC 7K62，1 vCPU，Docker 29.x，cgroup v2 |

远程实验目录 `/root/luban-virt-20261214`。脚本只在自己的目录里写文件，只停止/删除自己创建并名字以 `luban-virt-` 开头的容器；不删除远程任何既有文件、镜像或容器。

## 原理版

```sh
go run main.go
```

钉死的输入：一次 exit 的固定成本 5 µs（量级假设，不是本机实测）、小 IO 50,000 次/秒、1 Gbps、每包 20 字节链路开销、1 GiB 工作集、4 KiB / 2 MiB / 1 GiB 三种页。`core_milli` 是占用一个核的千分比。

两端逐字一致，sha1 `c3a3b4a67a01205de1387cb1c9f68de66563029d`（`local-principle.txt` / `remote-principle.txt`）。

## 生产版

```sh
sh capture.sh
```

采集五组证据：虚拟化判定（`systemd-detect-virt` / `lscpu` / `/proc/cpuinfo`）、`st` 与时间去向（`/proc/stat` / `vmstat` / `mpstat`）、vCPU 拓扑（`lscpu -e`）、virtio 队列与中断（`/proc/interrupts` / `ethtool -l ens17`）、KSM 与 cgroup v2 配额（`cpu.max` / `cpu.stat`）。

三条失败路径都留了真实回显：

| 路径 | 命令 | 本次现象 |
|---|---|---|
| 错误设备名 | `cat /sys/block/sda/mq` | `No such file or directory`，这台机器是 `vda` |
| 没有 libvirt | `virsh dommemstat demo` | `virsh: not found`，气球状态因此标未验证 |
| 内存限额太小 | `--memory 64m` 跑 `alloc.go` 写 200 MiB | `OOMKilled:true`、`ExitCode:137` |

配额有两组对照：`--cpus 0.1` 的 `cpu.max=10000 100000`，3 秒内 `nr_throttled=68`、`throttled_usec=5854523`；`--cpus 1` 的 `cpu.max=100000 100000`，`nr_throttled=0`、`throttled_usec=0`。这是 cgroup 配额节流，不是 `st`。

## 浮动说明

- `raw.txt` 里的中断计数、`cpu.stat` 的 `usage_usec`、`nr_periods`、`throttled_usec` 和时间戳每次运行都会变；可复现的判据是**有没有被节流**（`nr_throttled` 是否为 0、`throttled_usec` 是否远大于 0），不是具体数字。
- 远程只有 1 个 vCPU：`vmstat` 的 `st` 列三次采样都是 0，`mpstat` 的 `%steal` 是 0.50（2026-12-14 21:16 CST 复核为 0.51），远低于工单里的 15% 量级；`/proc/stat` 的 cpu 行第八个数值是开机累计的 st 节拍（本次 1230711），不能当当前百分比。无法在这台机器上实测宿主超卖、VM exit 次数、EPT violation、气球回收与跨 NUMA。正文把这些标为未验证并写明缺少的条件，没有拿原理版数字冒充实测。
- `vmx`/`svm` 在 guest 里可见只说明硬件辅助已打开；要测嵌套虚拟化的 exit 原因还需要宿主机权限与 qemu/libvirt，本次不具备。

## 可退

- `capture.sh` 结束前只停止并删除自己创建的 `luban-virt-busy`、`luban-virt-busy1`、`luban-virt-oom` 三个容器；复查 `docker ps -a --filter name=luban-virt` 为空。
- 没有改动 `/sys/kernel/mm/ksm/run`（保持 `0`），没有写宿主 cgroup，没有安装/删除远程软件包。
