# 48.0-etcd-basics：这一节所有命令的可跑环境

[48.0 etcd 上手：put/get、watch 与 lease](../../../v2/L4-组件与技术/48-配置与协调/48.0-etcd上手.md) 的两层演示。

## 环境（2026-12-12 远程实测）

- 服务器：Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic），x86_64，1 核 / 1.9G 内存
- Docker 29.10.2，镜像 `quay.io/coreos/etcd:v3.5.21`（钉死版本，单节点）
- 原理版：Go 1.27.1（标准库，零依赖，macOS 本机 `go run` 通过）
- 客户端端口只绑 `127.0.0.1:2379`；2380 是节点间口，单节点不映射
- **etcd v3.5 镜像精简到没有 `sh`**：所有重定向必须在宿主机一侧做；`docker exec` 喂 stdin（txn）必须带 `-i`

## 目录

| 文件 | 是什么 |
|---|---|
| `run.sh` | 一键起环境并跑完生产版全部操作（装 → 起 → 连 → 验 1–4 → 失败路径），输出落 `raw.txt` |
| `teardown.sh` | 退场：停并删容器、确认 2379 释放，输出追加到 `raw.txt` |
| `principle/main.go` | 原理版：129 行 Go（标准库），最小模型演 revision / watch 补放 / 租约到期 |
| `principle-raw.txt` | 原理版真实输出（rev 1–4，与正文手算逐条对齐） |
| `raw.txt` | 生产版全部真实回显（含五类失败路径原文） |

## 原理版怎么跑

```bash
cd principle && go run main.go
```

不需要任何容器与网络。换 TTL、改 key 重跑，输出格式不变。

## 生产版怎么跑

```bash
./run.sh          # 装 + 起 + 连 + 验 1–4 + 五类失败路径，约 1 分钟（含等租约过期的 8 秒）
./teardown.sh     # 退
```

跑之前确认 Docker 可用、2379 没被占用。`run.sh` 开头会先 `docker rm -f etcd0`，不会碰别的容器。

## 笔记（踩过的，别再踩）

- **第一次 put 的 revision 是 2 不是 1**：1 号留给空库起点，json 输出里 `revision:2`、`create_revision:2` 是正常现象。
- **容器里没有 `sh`**：`docker exec etcd0 sh -c "echo hi"` 报 `exec: "sh": executable file not found in $PATH`，退出码 127。容器内做不了重定向和管道。
- **`docker exec` 不带 `-i` 时 txn 报 `Error: EOF`**（退出码 3）：容器里的 etcdctl 读到空 stdin。三段式（比较 / 成功分支 / 失败分支）**每一段结尾都必须有空行**，包括最后一段，否则同样报 `Error: EOF`。
- **txn 比较语法**：目标可用 `value` / `mod` / `version` / `create` / `ver`，**key 和值都要带英文双引号**：`mod("/k") > "5"`。写成 `mod_revision(...)` 或不带引号会报 `invalid txn request`。
- **watch 补放历史**：`watch --rev=N` 把 N 以来发生过的事件按修订号顺序完整重放（含 DELETE）；前提是历史没被压缩，`compact N` 之后拿 ≤N 的旧号 get/watch 都报 `mvcc: required revision has been compacted`，这是策略性错误，重试无用，只能重读当前值从新修订号继续。
- **租约续约间隔约是 TTL 的三分之一**：TTL 300 的租约每约 100 秒续一次，短窗口观察 `keep-alive` 只能看到一条 `keepalived with TTL(300)`，不是卡死。
- **租约过期后 ID 变空号**：拿过期租约 put 报 `etcdserver: requested lease not found`；正确做法重新 `grant`，不要缓存租约 ID。
- **写入上限有两道墙**：2MB 报 `ResourceExhausted (2097167 vs. 2097152)`（客户端 gRPC 上限），1.6MB 报 `etcdserver: request is too large`（服务端 `max-request-bytes` 默认 1.5MB）。报错里带字节数对比的是客户端墙，`etcdserver:` 开头的是服务端墙。
- **`del` 的退出码恒为 0**：判断删没删到要看输出的条数（1 / 0）。
- **健康检查是「真提交一个提案」**：`endpoint health` 报 `successfully committed proposal` 才算活；`failed to commit proposal: context deadline exceeded` 在多节点集群里可能是共识问题，端口通不代表能用。
- **端口绑定**：实验用 `-p 127.0.0.1:2379:2379`，跨机器连不上是刻意的安全默认值；要开放必须先加 user/role/auth 与 TLS。
