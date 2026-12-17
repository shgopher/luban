# 11.9 中断、软中断与 CPU 时间去向：可复跑示例

- 对应正文：[11.9 中断、软中断与 CPU 时间去向](../../v2/L0-运行时底座/11-操作系统与内核基础/11.9-中断-软中断与CPU时间去向.md)
- 原理版：`principle/main.go`，`cd principle && go run main.go`
- 生产版：`prod/probe.go` + `prod/busy.go` + `prod/run.sh`，在 Linux 真机执行；原始回显在 `prod/raw/`。

## 原理版

本机 Go 1.27.1 / darwin arm64 与远程 Go 1.24.5 / linux amd64 逐字一致，去版本行后 sha1 `9df266d4b3b049266fa46b4aefd48059c187376c`：

```
窗口账：关中断 6 拍，到达 2/4/7 → 丢 2 个、接起 1 个
分摊账：12 个包，1 路 12 轮，4 路 3 轮，少等 9 轮
时间账：总增量 500 拍，忙 185 拍，使用率 370‰，si 占 100‰，wa 占 10‰
```

三笔账都只用整数：窗口账演示关中断期间的丢事件；分摊账演示同样 12 个包在 1 路和 4 路下要排几轮；时间账把 `/proc/stat` 前八列做差，忙 = 总增量 - idle - iowait。

## 生产版

远程 Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / Go 1.24.5 / 1 vCPU，执行 `bash run.sh`；回显 `prod/raw/remote.txt`，sha1 `0e11b55869e554ca060aa36e1c8b69a158685fbe`。本机 Docker 29.9.2 / ubuntu:24.04 / 内核 7.0.14-linuxkit / 8 vCPU 的 `/proc/softirqs` 分布见 `prod/raw/local-docker.txt`，sha1 `7b9627d1736c6dd81145344999674e0a8d91fd4c`。

真实回显要点：

- 空闲 3 秒：`CPU total=297 busy=10 used=33‰`，`SOFTIRQ delta NET_RX+51 RCU+116 TIMER+90`；
- 自启忙循环 3 秒：`CPU total=301 busy=301 used=1000‰ st=285‰`，说明宿主拿走的时间不能被应用优化拿回；
- 400 个 ping 包 4 秒：`NET_RX+883`，但 `si=0‰`——事件计数与 CPU 时间不同口径，短突发未必跨过一个 10ms 节拍；
- 失败路径：不存在的中断号、不存在的网卡、1 核机器写 `rps_cpus=f` 都真实失败（rc=1），最后一条报 `Value too large for defined data type`；
- 可退：`lo` 的 `rps_cpus` 从 `0` 写成 `1` 后读回 `1`，再写回 `0` 读回 `0`，原值保持一致。

## 浮动说明

- 生产版数字来自真实机器，随宿主负载与 SSH 流量变化；复跑时以「相对关系」为判据：`busy` 场景 `user` 明显涨、`st` 可能非零；ping 场景 `NET_RX` 增量远大于空闲。
- `/proc/softirqs` 是开机以来累计值，必须取两次做差；`probe.go` 已内置两读与做差。
- 生产脚本只写自建目录 `/root/luban-11.9-20261214/prod/`，只结束自己启动的 `busy` 进程，`rps_cpus` 写完立即恢复原值；没有删除远程任何文件或配置。


## 本轮补充：系统调用入口快照

对应正文新增小节「中断与异常的入口」「系统调用的入口」。

- 脚本：`extra/syscall-snapshot.sh`（Ubuntu 24.04 容器内运行）。它让 `cat` 阻塞在无写端 FIFO 的 `read` 上，再读 `/proc/<pid>/syscall`。
- 回显：`raw-syscall-snapshot.txt`。第一列 `63` 是 aarch64 的 `read` 系统调用号（x86-64 是 0），后面六个值是入口 6 个参数寄存器快照（`x0=0`、`x1=缓冲区`、`x2=0x20000`，`read` 只用前三个，后三个是残留值），最后两个是用户栈指针与 PC；`State: S (sleeping)`。数值随每次运行变化，判据是调用号 63、`State: S` 与参数个数。
- 未验证：逐次 syscall 事件（需要 `perf trace`/`bpftrace` 与 tracefs/BPF 权限，本次容器没有跑）。
