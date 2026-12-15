# 8.3 连接复用与 TIME_WAIT：原理版与生产版

对应：[8.3 连接复用与 TIME_WAIT](../../../v2/L0-运行时底座/8-网络/8.3-连接复用与TIME_WAIT.md)

两层演示各自独立可跑。原理版只起一个本机 HTTP 服务，数 `ConnState == StateNew` 的次数；生产版在 Ubuntu 24.04 的隔离网络命名空间里把临时端口范围缩到 101 个，真把 `cannot assign requested address` 跑出来，再对照池化后的连接数。两层共用同一组输入：500 个请求、32 并发、响应 2048 字节。

## 原理版：500 个请求各建多少条连接

前置：Go 1.22+（两个 `go.mod` 都钉 `go 1.22`），不需要 root、不需要外部服务。

```bash
cd principle && go run .
```

真实输出见 [`principle/raw-local.txt`](principle/raw-local.txt)（Go 1.27.1 / macOS）和 [`principle/raw-linux.txt`](principle/raw-linux.txt)（Go 1.24.5 / Ubuntu）。两端一致的三行：

```text
输入：500 个请求，32 并发，响应 2048 字节
手算：短连接新建 500 条；池上限 32，新建不应超过 32 条
短连接：新建 500 条
连接池：新建 32 条
```

耗时一行两端不同（本机 37ms / 8ms，远程 543ms / 108ms），会随机器负载漂移，不参与对拍；正文只引用不漂移的连接数。

## 生产版：Ubuntu 真机端口耗尽、池化与可退

前置：Ubuntu 24.04.1 / 内核 6.8.0-48-generic、Go 1.24.5、`iproute2 6.1.0` 的 `ss`、能 `unshare -n` 的 root。实验只改**隔离网络命名空间内**的 `ip_local_port_range`、`tcp_tw_reuse`、`tcp_timestamps`，宿主参数保持原值；端口用 127.0.0.2 的 18080–18083，避开 127.0.0.1 上其它实验占用的同号端口。

```bash
# 在自建目录里跑；只写本目录，只 kill 本脚本启动的进程
cd /root/luban83-verify-20261214/8.3-connection-reuse
bash production/run.sh
```

原始回显在 [`production/raw/`](production/raw/)：

| 文件 | 测了什么 | 真实结果 |
|---|---|---|
| `env.txt` | 版本与宿主参数（只读） | Ubuntu 24.04.1；宿主 `ip_local_port_range=32768 60999`、`tcp_tw_reuse=2`、`tcp_timestamps=1`、`tcp_fin_timeout=60`、`tcp_max_tw_buckets=8192` |
| `short-exhaust.txt` | 101 个临时端口下的短连接 | 第 101 次成功后，`ss` 看到 101 条 TIME_WAIT；第 102 次 `dial tcp 127.0.0.2:18080: connect: cannot assign requested address` |
| `short-exhaust.txt` | 同样小端口范围，改用 32 条连接的池 | 500 请求 `fail=0`，服务端 `NEW 32`，`ss` 看到 32 条 TIME_WAIT |
| `pool-and-rollback.txt` | 突发流量下 `MaxIdleConnsPerHost` 用默认 2 | 640 请求、20 波、32 并发：新建 602 条 |
| `pool-and-rollback.txt` | 同样突发流量，显式设 32 | 640 请求只新建 32 条；本次在 127.0.0.2 上的监听数回到 0 |

`elapsed` 一行同样是浮动值，不参与双端对拍；只用 `fail`、`NEW` 计数和 `ss` 计数做证据。

远程只在自建目录 `/root/luban83-verify-20261214/8.3-connection-reuse/` 写入并运行过；没有删除远程任何既有文件、目录、容器或数据，宿主 sysctl 与防火墙未改动，网络命名空间随脚本退出销毁。SSH 使用公钥认证，用户提供的口令未使用、未落盘。
