# 12.4 共享状态调度：这一节所有命令的可跑环境

[12.4 共享状态调度：快照决策、CAS 提交与冲突重试](../../../v2/L0-运行时底座/12-集群资源调度/12.4-共享状态调度.md) 的两层演示。

## 环境（2026-12-14 本机 + 远程实测）

- 本机：Darwin 24.6.0 arm64，Go 1.27.1，Docker 29.9.2
- 远程：Ubuntu 24.04.1（6.8.0-48-generic）x86_64，Go 1.24.5，Docker 29.10.2
- 生产版镜像：`quay.io/coreos/etcd:v3.5.16`（两端同一 tag，单节点）
- 客户端端口：宿主机 `12382` → 容器 `2379`，只绑 `127.0.0.1`
- 远程走公钥 BatchMode，用户给的口令未用、未落盘；只在 `/tmp/luban124-verify-20261214/` 新建目录与容器。两端均未删除任何容器、镜像、网络、目录或数据。

## 目录

| 文件 | 是什么 |
|---|---|
| `principle/main.go` | 原理版：标准库 Go，4 个调度器 × 3 任务，快照决策 + CAS 提交 + 有限重试 |
| `principle/raw-local.txt` / `principle/raw-remote.txt` | 原理版两端真实输出，逐字一致，sha1 `584b9d54f54c0dc547748c981b1211b2893ca578` |
| `prod/run.sh` | 生产版：装 → 起 → 连 → 验 → 四类失败路径 → 串行退路，输出落 `raw.txt` |
| `prod/raw.txt` / `prod/raw-remote.txt` | 生产版本机与远程原始回显；核心判定行逐字一致（集群 ID、时间戳、耗时会漂） |
| `prod/remote-summary.txt` | 远程核心判定行摘录 |

## 原理版怎么跑

```bash
cd principle && go run main.go
```

不需要 etcd、容器或网络。go.mod 钉的是语言版本，不拉任何依赖；输出中的 12/12、4 次冲突、5 次冲突都由固定输入算出，不是写死的常量。

## 生产版怎么跑

```bash
cd prod && ./run.sh
```

跑完先看 `raw.txt` 里的四行判定：A 成功、B 首次未通过、B 重试成功、串行退路 2 次提交 0 冲突。

**退场命令只打印、未执行**（需要你确认后才自己跑）：

```bash
docker stop luban124-etcd-124
docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 del --prefix /luban124/
docker rm luban124-etcd-124
```

重跑同一个容器会保留旧键，修订号继续增长；判定行不变。要拿到和 `raw.txt` 一样的修订号（n0=2、n1=3），需要换新容器名与端口，或由你确认后清理本次自建容器。

## 笔记（踩过的，别再踩）

- `etcdctl txn -w json` 成功时输出 `"succeeded":true`；**比较失败时 JSON 里直接没有 `succeeded` 字段**，但退出码仍是 0。CI 不能只看 `$?`。
- 三段式 txn（比较 / 成功分支 / 失败分支）每段末尾都要空行；`docker exec` 喂 heredoc 必须带 `-i`，否则 `Error: EOF`、退出码 3。
- `get -w fields` 里 `ModRevision` 才是比较用的号；`CreateRevision` 和 `Version` 不是。用 `awk` 从同一行取第二个冒号后的数字。
- 连错端口报 `Error: unhealthy cluster`、退出码 1，属于环境问题；不要把它当成乐观并发冲突去重试。
- etcd 3.5 的精简镜像里没有 `sh`，重定向要在宿主机一侧做。
- 本机和远程的 `ClusterID`、`MemberID`、时间戳、健康检查耗时必然不同；对齐的是判定行与修订号，不是整份 raw。
