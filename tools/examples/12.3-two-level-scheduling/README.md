# 12.3 两层调度 · 示例区

对应节：[12.3 两层调度：分工、offer、过期的代价](../../../v2/L0-运行时底座/12-集群资源调度/12.3-两层调度.md)

两层：原理版用纯 Go 把 offer 过期的浪费算成可复跑的整数账；生产版用真实 HTTP 服务跑通 offer 的接受、拒绝、过期回收协议。两层是同一套 offer 语义，前者证明机制、后者证明怎么对接。

## 原理版 · principle/

- 跑法：`cd principle && go run .`（需 Go 1.21+，无外部依赖）。
- 做什么：2000 个 1 核任务，每 100 个里 7 个框架决策耗时 6 轮、其余 1 轮；对比 TTL=5 与 TTL=6 的命中、过期、浪费。
- 两端回显：`raw-local.txt`（本机 Go 1.27.1 / darwin arm64）、`raw-remote.txt`（远程 Ubuntu 24.04.1 / Go 1.24.5 / linux amd64），逐字一致，sha1 同为 `59a6f5ff59f2ee17220f4ea2ab688956aad550f4`。
- 关键输出：TTL=5 → 命中 1860 / 过期 140 / 7.0% / 浪费 5600 核·轮；TTL=6 → 命中 2000 / 过期 0。

## 生产版 · prod/

- 跑法：`cd prod && sh run.sh`；端口冲突时 `PORT=18094 sh run.sh`。
- 前置：Go 1.21+、`curl`；服务只监听 `127.0.0.1`，不对外开放；脚本只 kill 自己启动的 PID。
- 做什么：起 HTTP 服务当 Master/Allocator，用 curl 扮演框架，跑四条路径——TTL 内接受（200）/ 重复接受（409）/ 立即 decline 归还 / 过期接受（410）/ 不存在（404），最后打印账本。
- 时间用逻辑时钟 `POST /tick` 推进，不依赖 wall-clock，故两端逐字一致。
- 两端回显：`raw-local.txt` / `raw-remote.txt`，sha1 同为 `33f76cd01f78d28c55ca4f5fff4aaab1a2e41acd`。
- 账本：`allocated=3 accepted=1 declined=1 expired=1 offered=0 tick=3`，三份报价都有明确终态。

## 浮动说明

- 两层的输出全部由整数规则与逻辑时钟决定，无时间戳、无随机数、无 wall-clock，跨机器稳定。
- 端口 18093 若被占用，按上面 `PORT=` 改写；回显内容不含端口，不受影响。
- 未在示例中覆盖的部分（ZooKeeper 选主、master 高可用、agent 的 cgroup 隔离）本环境不具备条件，正文标「未验证 + 缺什么」，未编造数字。
