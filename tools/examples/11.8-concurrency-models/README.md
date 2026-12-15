# 11.8 示例区：单机四种并发模型

对应正文：[11.8 单机高性能模式](../../v2/L0-运行时底座/11-操作系统与内核基础/11.8-单机高性能模式.md)

本目录提供两层演示：`main.go` 是原理版（纯 Go 整数账，不依赖真实组件）；`prod/` 是生产版（真 Linux 上量创建成本，再用 Redis 与 Nginx 看单循环被阻塞和配置回退）。

## 环境

| 端 | 系统 | Go | 其它 |
|---|---|---|---|
| 本机 | macOS（darwin/arm64） | go1.27.1 | — |
| 远程 | Ubuntu 24.04.1 LTS（linux/amd64），内核 6.8.0-48-generic，1 逻辑 CPU | go1.24.5 | gcc 13.3.0、Docker 29.10.2、Redis 7.4.1、Nginx 1.27.5-alpine |

远程回显经 `tr -d '\r'` 去掉 PTY 回车符，除此之外不改一个字。远程实验目录 `/root/luban118-probe`，只新建该目录下的文件和 `luban118-*` 容器；不删除远程任何既有内容。

## 原理版

```sh
go run main.go
```

固定一万连接、每连接一次请求，打印四种模型的执行单元数、fd 数、启动成本、系统调用成本与切换成本。两端输出逐字一致，sha1 `6be91c8a5c12addb0ea38786e83c7c542231a78e`（`local-principle.txt` / `remote-principle.txt`）。单位成本是模型参数，取自生产版实测数量级后取整，不是基准测试成绩。

## 生产版

```sh
cd /root/luban118-probe && bash run.sh
```

脚本做三件事：

1. `costs.go`：起 200 个进程、200 个线程、注册 200 个 fd、空转 200 轮 epoll，取平均。线程一处用 cgo 调 pthread——Go 的 goroutine 不映射成 OS 线程，纯 Go 量不到；这是目标 API 只由 C 库提供的例外，理由写在源码注释里。
2. `redislat.go`：真 Redis 7.4.1 上量 50 次 PING；再用 Lua 忙循环占住唯一事件循环，量紧随其后 PING 的等待；最后把 `maxclients` 临时调成 10，同时打开 12 条连接看被拒几条，再改回 10000。
3. Nginx 1.27.5-alpine：好配置 / `worker_connections 0` 坏配置 / 改回好配置的 `nginx -t` 三态，附 master 与 worker 的 `ps` 输出。

### 浮动说明

- `costs.go` 的纳秒数每次不同：单核机器上调度抖动明显。判据是量级关系（进程 ≫ 线程 ≫ fd 注册），不是具体小数。
- `ping` 的 min/avg/max 每次不同；判据是"正常时微秒级、慢回调期间毫秒级"的倍数关系。
- `maxclients=10` 时被拒的连接数取决于已有连接数。可复现的判据是报错文本 `-ERR max number of clients reached` 出现，以及 `CONFIG SET maxclients 10000` 返回 `+OK`。
- Nginx 报错的时间戳与进程号每次不同；判据是坏配置 `test failed`、默认配置 `test is successful`。

### 为什么不删除实验产物

按本项目约定，不私自删除远程服务器上的任何内容。容器 `luban118-redis`、`luban118-nginx` 与目录 `/root/luban118-probe` 均保留。`redislat.go` 的 `CONFIG SET maxclients 10000` 是参数回退；Nginx 的"回退"是重新跑一次默认配置的 `nginx -t`——因为坏配置写在新文件里，运行中的服务从未被改坏。

## 原始输出

`raw-prod-remote.txt` 是生产版完整回显；`local-principle.txt` 与 `remote-principle.txt` 是双端原理版回显。正文里的每个数字都能在这三个文件里找到出处。
