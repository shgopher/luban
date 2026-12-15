# 11.13-ipcbench：两进程 IPC 的原理账与生产实测

[11.13 进程间通信选型](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.13-进程间通信选型.md) 的配套代码。所有基准都是**两个真实进程**：父进程计时，子进程由父进程拉起做对端；没有 `net.Pipe`、没有内存仿真。

## 原理版：两行输出，两端逐字一致

```bash
cd tools/examples/11.13-ipcbench
go run ./principle
```

固定输入三条消息 1 / 4096 / 8192 字节，只数通道动作，不测墙上时间。输出：

```text
pipe bytes=12289 copies=24578 roundtrips=3
shm  bytes=12289 copies=0 roundtrips=3
```

手算：三条消息共 12289 字节；管道每次往返「用户→内核→用户」，共 12289×2 = 24578 字节拷贝；共享内存两个视图指向同一页，拷贝字节为 0，但 `seq` 的发布顺序与自旋等待由使用者自己承担。本机 Go 1.27.1（darwin/arm64）与远程 Go 1.24.5（linux/amd64）输出 sha1 均为 `b76f4b1820e6574e8bcf7dd72640a53d5dc884a5`，原始回显见 `raw/principle-local.txt` / `raw/principle-remote.txt`。

## 生产版：两套 Linux 环境，不跨平台比较绝对值

| 环境 | 内核 | CPU 可见数 | `net.unix.max_dgram_qlen` | 原始回显 |
|---|---|---|---|---|
| 远程 Ubuntu 24.04.1 LTS | 6.8.0-48-generic x86_64 | 1 | 512 | `raw/remote-ubuntu-1vcpu.txt`、`raw/remote-dgram-1200.txt`、`raw/remote-strict-rerun-20261214.txt` |
| 本地 Docker Desktop 29.9.2 / Alpine 3.20 | 7.0.14-linuxkit aarch64 | 8（`--cpus=2` 配额） | 10 | `raw/docker-linuxkit-2quota.txt` |

远程跑法（在自建目录里操作，程序不删除任何已有文件）：

```bash
mkdir -p /root/luban1113-verify-20261214
scp -r tools/examples/11.13-ipcbench/. root@<host>:/root/luban1113-verify-20261214/
ssh root@<host> 'cd /root/luban1113-verify-20261214 && bash prod/run.sh'
ssh root@<host> 'cd /root/luban1113-verify-20261214 && ./prod/bin/dgram -n 1200'
```

本地容器跑法（先用 Go 交叉编译静态二进制，容器 `--rm`）：

```bash
cd tools/examples/11.13-ipcbench
mkdir -p bin-linux
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin-linux/bench ./prod/bench
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin-linux/dgram ./prod/dgram
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin-linux/sig ./prod/sig
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin-linux/pipesize ./pipesize
docker run --rm --cpus=2 -v "$PWD":/work -w /work alpine:3.20 sh prod/run-bin.sh
```

`-kind pipe|unix|tcp|shm`、`-mode lat|tput|crash`、`-size 字节`、`-n 次数`。`-child` 是父进程内部参数，不要手工传。

## 可复现判据与浮动说明

- 延迟绝对值随 CPU 数、配额与调度浮动；**只看同一环境内的横向次序**。远程 1 vCPU 上共享内存自旋 p50 为 2.241108ms，两核配额容器为 167ns，这不是同一档数字，不能混用。
- dgram 丢包：`attempted > sent` 且 `blocked > 0` 就是队列满。远程 200ms 发送窗口内 `sent=278 / blocked=922`，容器 `sent=11 / blocked=1189`；`sent` 的具体值随窗口与队列深度变化，不承诺固定数。
- 信号合并：先 `SIGSTOP` 子进程，再发 3 个 `SIGUSR1`，`delivered=1`（两端一致）。
- 对端崩溃：`-mode crash` 中子进程立刻退出，父进程等 ack 到 2 秒超时，`exit=2`；可退路径是把 `-kind` 改回 `pipe`，同机延迟实测重新出数，严格复核单独打印 `rollback-exit=0`。
- 程序只用带 PID 的唯一 socket / shm 路径，不调用 `os.Remove`；实验残留留在各自目录供复核，清理需人工确认。

## 参数出处

`pipe-max-size=1048576`、`PIPE_BUF=4096`、`F_GETPIPE_SZ=65536` 来自两套 Linux 环境真实回显；`unix_max_dgram_qlen` 两套环境不同，正文按环境标注。`pipesize/` 只在 Linux 有意义（macOS 没有 `F_GETPIPE_SZ`）。

2026-12-14 21:16 在同一台远程机器上新建目录复跑，未删除任何已有内容。原理版两行输出与 sha1 `b76f4b1820e6574e8bcf7dd72640a53d5dc884a5` 不变；生产版绝对值漂移（共享内存 p50 `2.241108ms` → `1.99866ms`，管道 p50 `9.518µs` → `9.478µs`），而 dgram 仍丢包、崩溃路径仍 `exit=2`、回退路径仍 `rollback-exit=0`。完整回显见 `raw/remote-strict-rerun-20261214.txt`。

> 原先「125ns」来自更早的双核环境实测；本次两核配额容器测到 p50=167ns，远程 1 vCPU 测到 p50=2.24ms。正文以本次可复跑数据为准。
