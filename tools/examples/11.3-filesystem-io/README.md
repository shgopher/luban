# 11.3 文件系统与 IO 模型 · 示例区

对应节：[11.3 文件系统与 IO 模型：写盘、等待、观测](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.3-文件系统与IO模型.md)

两层：原理版用纯 Go 把「12 条 4KiB 日志的写次数与 fsync 次数」和「1000 连接的等待方式」算成可复跑整数账；生产版在真实 Ubuntu 上调用 `write` / `fsync` / `O_DIRECT`，并用 `strace` 从进程外部核对次数。

## 原理版 · principle/

- 跑法：`cd principle && go run .`（需 Go 1.21+，无外部依赖）。
- 做什么：12×4096B = 49152B；每 5 条刷一次 → `fsync=3`，逐条刷 → `fsync=12`；1000 连接一轮，阻塞 1000 次等待 / 非阻塞 1000 次轮询 / `epoll` 1 次 `epoll_wait` 拿 1000 个就绪事件。
- 两端回显：`raw-local.txt`（本机 Go 1.27.1 / darwin arm64）与 `raw-remote.txt`（远程 Ubuntu 24.04.1 / Go 1.24.5 / linux amd64）逐字一致，sha1 同为 `fe0bc6a69862dc031e378ca3e60535e8ecc026a9`。
- 账本性质：教学模型，数字由常量推出，不承诺设备耗时或 QPS。

## 生产版 · prod/

- 跑法：Linux 上 `cd prod && sh run.sh`；输出可重定向留证。脚本只写 `WORKDIR`（默认 `./run-artifacts`）自建目录，不改 `/etc`、不改 sysctl、不删文件。
- 前置：Go 1.21+、`strace`、`sysstat`（`iostat`）；程序只在 Linux 编译（`//go:build linux`）。
- 四条路径：缓冲写 `fsync=0`；批量同步 `fsync=3`（strace 外部计数一致）；`O_DIRECT` 未对齐 `EINVAL` exit=3；`/dev/full` 写满 `ENOSPC` exit=3。另读 `/sys/block/loop0/queue/scheduler` 与 `iostat -x` 一屏。
- 真实回显：`prod/raw/raw-remote.txt`（远程 Ubuntu 24.04.1 / 内核 6.8.0-48-generic / Go 1.24.5 / Docker 29.10.2）。本机 macOS 无 Linux sysfs 与 `O_DIRECT` 常量，Docker 容器内安装工具链超时退出 137，标「本机未验证 + 缺可用 Linux 容器工具链」，未编第二套数字。
- 可退：无系统设置变更；演示进程自行退出；若曾临时改 `readahead`，写回读到的原值。

## 浮动说明

- 原理版无时间戳、无随机数、无 wall-clock，跨机器稳定。
- 生产版中 `iostat -x` 的 `await` / `%util` / `aqu-sz` 是采样值，会随机器负载变化；正文只把它们当字段解释，不给固定阈值。
- 调度器一行随设备而变：远程 `loop0` 是 `[none] mq-deadline`，本机 Docker linuxkit 内核是 `[none] mq-deadline kyber`，正文明确标为不同设备样本。
- 未验证项：`io_uring` 最小程序、`fio` 基线、云盘性能上限——环境缺相应程序或盘型，正文标「未验证 + 缺什么条件」。


## 本轮补充：fd 三层模型

对应正文新增小节「fd 的三层模型：描述符、打开文件描述与 inode」。

- 源码：`extra/fd/main.go`
- 跑法：`docker run --rm -v "$PWD/extra/fd:/work" -w /work golang:1.27.1-bookworm sh -c 'GO111MODULE=off go run main.go'`
- 回显：`raw-fd.txt`：两次独立 `open` 偏移各自为 1/2；`dup` 共享描述后写一次两者偏移都变 2；新 `open` 从 0 读。判据是不变量：共享描述共享偏移，独立打开各有偏移。
- 未验证：文件锁（`flock` 与 `fcntl`/OFD 锁）对照实验，正文只写模型与差异。
