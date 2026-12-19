# 72.5-sync：跨地域读写与一致性

[72.5 跨地域读写与一致性](../../../v2/L4-组件与技术/72-国际化与多地域/72.5-跨地域读写与一致性.md) 的配套实验：两个 Docker 容器扮演两个"地域"，各自在出口加 40 ms 延迟（合起来 RTT ≈ 86 ms，对应洛阳↔新加坡量级），中间跑 PostgreSQL 16 流复制。

## 目录

| 路径 | 是什么 |
|---|---|
| [`principle/main.go`](principle/main.go) | **原理版**：纯标准库，不装数据库，用一条"延迟线"模拟单主复制，输出四种提交模式的 ack 与陈旧窗口 |
| [`bench/main.go`](bench/main.go) | **生产版采样器**：连真实 PostgreSQL，量提交延迟 / 陈旧窗口 / 读路径 / 写后读 |
| [`setup.sh`](setup.sh) | 建两容器 + `netem` 40 ms + 主备流复制 + 五张实验表（幂等，统一 `luban725` 前缀） |
| [`run.sh`](run.sh) | 一次性跑完全部实验，原始输出落到 [`raw/`](raw/) |
| [`run-remote.sh`](run-remote.sh) | 同一套实验在远程 Ubuntu 上的编排（先 `setup.sh` 再采样） |
| [`raw/`](raw/) | 真实回显，正文引用的一手数据 |

## 跑法

**原理版**（不需要数据库，任何有 Go 的机器）：

```bash
cd principle && go run .
```

**生产版**（需要 Docker，容器即用即删）：

```bash
sh setup.sh      # 建两容器 + 流复制（约 1 分钟）
sh run.sh        # 跑六组实验，输出写进 raw/
```

`run.sh` 里的 `round()` 会用 `ALTER SYSTEM` + `pg_reload_conf()` 在异步 / `on` / `remote_apply` 之间切换，切换前后各跑 300 次单行 INSERT，所以三种模式用的是同一张表、同一台主库，只有同步级别不同。

`bench` 依赖 `github.com/lib/pq`。离线或代理不通的机器上，先执行 `go mod vendor`（仓库里已带 `vendor/`），再用 `go build -mod=vendor` 编译。

## 关键数字（2026-12-18，macOS 15.6 / Apple M1 / Docker Desktop 29.9.2 / PostgreSQL 16.16 / Go 1.27.1）

- 链路：`ping` 往返 min/avg/max = 80.592 / 82.324 / 85.598 ms
- 提交延迟 p50：异步 **0.44 ms**、`on` **85.53 ms**、`remote_apply` **85.37 ms**
- 异步复制可见滞后：min 40.9 / p50 **42.5** / p95 44.5 / max 51.2 ms；45 ms 阈值下本地读覆盖率 98.0%
- 20 万行突发：主库提交 2.195 s，副本在提交后 303 ms 追平，`replay_lag` 从 80.6 ms 涨到 279.9 ms
- 读路径 p50：本地点查 0.17 ms、跨区点查 172.69 ms（`psql` 简单协议 84.6 ms）；本地 `count(*)` 10.2 ms、跨区 103.8 ms
- 写后读：提交→副本可读 p50 46.8 ms；写响应到达后再读还要 p50 3.9 ms

## 哪些数字会漂

- **提交延迟的 p95/p99** 在共享宿主机上抖动明显（异步 p99 曾测到 37 ms、max 109 ms），要用中位数与 p95 判断，不要用单次最大值下结论。
- **突发追平时间**取决于宿主磁盘 fsync 速度：本机 20 万行提交用了 2.195 s，机器更快时"提交后追平"会更长（因为提交结束得更早）。
- **跨区点查的 172.69 ms 与 84.6 ms** 的差别来自协议往返次数（`lib/pq` 带参数两趟、`psql` 简单协议一趟），不是链路变化。

## 清理

```bash
docker rm -f luban725-a luban725-b
docker network rm luban725-net
rm -rf /tmp/luban725-share
```

容器与网络都带 `luban725` 前缀，只删自己的，不碰机器上其它容器。

## 说明

正文与 `raw/` 里的数字同源：正文不写 `raw/` 里没有的数。远程 Ubuntu 服务器（1 核 2G、根分区 100%）上跑这套实验时，20 万行写入把根分区写满导致实验中断，最终数据取自本地 Docker；远程环境的具体情况见 72.5 的审查报告。