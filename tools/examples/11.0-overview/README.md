# 11.0 操作系统与内核基础 · 概论示例区

对应正文：[第 11 章 概论](../../../v2/L0-运行时底座/11-操作系统与内核基础/0-概论.md)。

## 原理版

目录：`principle/main.go`。只用 Go 标准库，不联网、不读 `/proc`、不取时间、不用随机数；数字写死为教学模型，不是任何机器的实测值。

```bash
cd principle
go run main.go
```

输出在 `principle/raw-local.txt`（本机 Go 1.27.1 / macOS）与 `principle/raw-remote.txt`（远程 Go 1.24.5 / Ubuntu 24.04.1）。两份 stdout 逐字一致，sha1 均为 `32fa90f0da147bd5af742eec20150bbbfae8dae2`。

## 生产版

目录：`prod/main.go`、`prod/config.*.env`、`prod/run.sh`。服务监听 `127.0.0.1:18096`，启动前要求配置为 0600、绑定回环地址、模式为 strict；任一不满足退出码 2。脚本会跑三条坏配置、十条好路径请求、一条非法参数请求，最后通过 `/shutdown` 停掉自己启动的进程。

```bash
cd prod
sh run.sh
```

输出在 `prod/raw-local.txt` 与 `prod/raw-remote.txt`，逐字一致，sha1 均为 `c40bb39a445f002cd6ff8b3a0de220029b59eb72`。远程真实 `/proc` 证据在 `prod/raw-evidence.txt`（sha1 `69b6ad57ad0e1856eb9307d9d4fdbc0b75a70ff6`）：`/proc/meminfo` 前三行、`/proc/stat` 前两行、`/proc/net/softnet_stat` 第一行。这份证据随机器与时间变化，不参与两端逐字比对。

远程路径 `/root/luban110-overview/` 只做创建与写入；没有删除远程任何文件、目录、容器或镜像。口令未写入任何文件，远程走已配置的公钥认证。

## 哪些数会漂 / 哪些没验证

- `/proc/stat` 与 `/proc/net/softnet_stat` 是开机累计值，每次读都会变；判断要用两次快照之差，正文里的教学模型不拿它们当实测。
- `sendfile+SG` 的零 CPU 拷贝成立前提是网卡支持并启用 SG-DMA；远程主机只有 1 vCPU，未验证硬件散射收集是否真的生效，正文标为未验证。
- 远程主机 1 vCPU、约 2 GiB 内存；生产版里的「16 / 1000 worker」是配置里的模型输入，不是这台机器实际开出的线程数。
- 没有测缓存未命中率或 TLB 未命中率；「工作集被挤掉」是机制解释，不是本机实测。要测需性能计数器与多核主机，标为未验证。
