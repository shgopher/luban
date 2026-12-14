# 21.5 Raft 选主：示例区

对应章节：[21.5 Raft 选主：任期、投票规则、随机超时](../../../v2/L1-分布式原理/21-共识与选主/21.5-Raft选主.md)。

## 目录

- `principle/`：原理版，5 节点选举简化模型，固定超时 vs 随机超时，10000 次试验。`go run .` 直接跑。
- `vote/`：`RequestVote` 的「日志至少一样新」比较函数，三组输入的真实判定。`go run .` 直接跑。
- `production/run.sh`：生产版，真实 etcd 3.5.16 三节点集群（另起一组 `--pre-vote=false` 做对照），一次跑完五个场景。
- `raw/`：本机与远程服务器的原始回显。

## 跑法与前置

本机需要 Go 1.24+ 与 Docker；远程验证环境是 Ubuntu 24.04.1 / Go 1.24.5 / Docker 29.10.2。

```bash
cd principle && go run .          # 随机超时模拟，输出 Markdown 表
cd ../vote && go run .            # 投票规则三组判定
cd .. && PREFIX=luban215b bash production/run.sh | tee raw/local-production.txt
```

远程复跑（只新建自有网络与容器，不删除任何既有对象）：

```bash
ssh root@HOST 'PREFIX=luban215r bash -s' < production/run.sh > raw/remote-production.txt 2>&1
ssh root@HOST 'mkdir -p /tmp/luban215-principle' && \
  ssh root@HOST 'cat > /tmp/luban215-principle/main.go' < principle/main.go && \
  ssh root@HOST 'cat > /tmp/luban215-principle/go.mod' < principle/go.mod && \
  ssh root@HOST 'cd /tmp/luban215-principle && go vet ./... && go run .' > raw/remote-principle.txt
```

## 真实输出

- 原理版 `raw/local-principle.txt` 与 `raw/remote-principle.txt` 逐字一致：固定超时 0.0% / 20.00 轮 / P50 20020ms；随机超时 RTT=1ms 100.0% / P50 1129ms / P99 1600ms；RTT=30ms 99.8%；RTT=100ms 97.7% / P99 2646ms。种子固定为 42。
- 投票规则 `raw/local-vote.txt` 与 `raw/remote-vote.txt` 逐字一致：候选 `(3,3)` vs 投票人 `(2,2)` 赞成；`(2,3)` vs `(3,2)` 拒绝；`(2,2)` vs `(2,2)` 赞成。
- 生产版 `raw/local-production.txt` 与 `raw/remote-production.txt`：除节点 ID、时间戳、容器名和 2.53s / 2.57s 的检测耗时外，五个场景结论一致。主节点被停后 term 2→3、key 可读；只剩 1/3 节点时 `context deadline exceeded`（rc=1），重启后恢复；PreVote=true 时隔离节点回归 term 与 leader 不变，PreVote=false 对照 term 2→7 且 leader 被抢。

## 浮动说明

- 生产版的节点 ID 由 etcd 启动时生成，每次新建集群都不同；正文只引用结论列，不引用具体 ID。
- 切主检测耗时含容器停止与 0.2s 轮询间隔，本机 2.53s、远程 2.57s；原理版 P50 1129ms 只算选举本身，两者口径不同。
- 隔离 6 秒后 pre-vote=false 的终值可能是 7 或其它整数，取决于 NTP 与调度；正文只写「远高于隔离前的 2」这一可复现结论。
- 所有容器与网络都是本示例新建（前缀 `luban215*`），未删除既有对象；如需清理，请先列清单并得到明确确认。
