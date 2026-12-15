# 11.5 零拷贝：可复跑实验

本目录是 11.5 节的全部实测来源。`main.go` 是原理版（纯 Go 整数账），`server.go` + `trace-demo.sh` 是生产版（真实 Go HTTP 服务 + strace）；`raw.txt` 与 `local-*` / `remote-*` 保存原始回显。

## 环境

| 端 | 系统 | Go | 其它 |
|---|---|---|---|
| 本机 | macOS（darwin/arm64） | go1.27.1 | — |
| 远程 | Ubuntu 24.04.1 LTS（linux/amd64） | go1.24.5 | strace 6.8、curl 8.5.0、内核 6.8.0-48-generic |

远程回显经 `tr -d '\r'` 去掉 PTY 的回车符，除此之外不改一个字。远程实验目录 `/root/luban-zc-20261214`，脚本只创建该目录下的文件；不删除远程任何已有内容。

## 原理版

```sh
go run main.go
```

固定 12 MiB 文件、3 次请求，打印四条路径的搬运次数、CPU 拷贝次数、系统调用次数与 CPU 字节数。

两端逐字一致，sha1 `bf25350c2789ed33a414c7ada17755777796a30e`（`local-principle.txt` / `remote-principle.txt`）。

## 生产版

```sh
sh trace-demo.sh
```

生成 12 MiB 确定性载荷（sha1 `9f3604a423f97d93ed5f0f4d60bab9f57d540c79`），编译 `server.go`，用 strace 跟四条真实 HTTP 请求：

| 路径 | 服务端模式 | 请求 | 判据 |
|---|---|---|---|
| 原样发送 | `plain` | `GET /file` | `sendfile>0`，只有 2 次 512 字节的嗅探 `read` |
| gzip 改写 | `gzip` | `GET /file` | `sendfile=0`，`write(4,…)` 把压缩后的 12256 字节写出 |
| 强制回退 | `nowrap` | `GET /file` | `sendfile=0`，385 次 `read(7,…)` + 386 次 `write(4,…)` |
| 单段 Range | `plain` | `Range: bytes=0-1023` | HTTP 206，`sendfile=1`——Go 1.24.5 的单段 Range 仍走 sendfile |

端口固定为 38080–38083（避开机器上已有的 18080/28080 等服务）。脚本结束前只结束自己起的 `zcserver`，不碰其它进程。

### 浮动说明

`sendfile` 的调用次数会随 socket 缓冲区和调度变化：多次实测分别为 3、6、7 次，因为非阻塞 socket 上的 `sendfile` 会返回 `EAGAIN`，由 netpoll 重试。**可复现的判据是 `sendfile=0` 还是 `>0`，不是它的具体次数。** 文件 fd 与 socket fd 在不同机器上也会变（本次均为 7 和 4），判据看 `openat(...,"payload.bin") = N` 与 `sendfile(M, N, ...)` 的配对，不固定数字。

### SG-DMA 前提

脚本读默认路由网卡的 `ethtool -k`，本次 `default_if=ens17`，`scatter-gather: on`。这说明网卡硬件具备 scatter-gather 能力，但**本实验没有直接测到 NIC 从页缓存取数据的 DMA**（strace 看不到 DMA），所以“两搬运、零 CPU 拷贝”这一档只由原理版给出账，生产版只验证到系统调用层。

## 可退

- 生产版四条路径都只监听 `127.0.0.1` 的高端口，脚本结束即停。
- `nowrap` 模式把 `http.ResponseWriter` 包一层、不暴露 `io.ReaderFrom`，是“线上发现 sendfile 不适用时退回普通拷贝”的最小可执行样例；改回 `plain` 即恢复。
- 没有删除远程任何文件、容器、镜像或目录。
