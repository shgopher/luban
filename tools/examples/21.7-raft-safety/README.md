# 21.7 Raft 安全性证明：示例区

对应章节：[21.7 Raft：安全性证明](../../../v2/L1-分布式原理/21-共识与选主/21.7-Raft安全性证明.md)。

## 目录

- `vote/`：`RequestVote` 的「日志至少一样新」逐票判定，7 组输入；含原稿错误版 S4 必须拒绝 S1 的反例。`go run .` 直接跑。
- `figure8/`：论文 Figure 8 的完整时序，纠正原稿在 (b) 的错误（原稿把 S5 的 `[1,3,3]` 复制给 S3/S4，导致 (c) 的当选不可能）。每次选举都用同一个 `upToDate` 逐票判定。`go run .` 直接跑。
- `production/run.sh`：真实 etcd 3.5.16 三节点集群，五个场景观察四条安全性性质：已提交条目跨任期不丢、leader 完整性、多数派相交保护、日志匹配修复。
- `raw/`：本机（Go 1.27.1/darwin、Docker 29.9.2）与远程服务器（Go 1.24.5/Linux 6.8、Docker 29.10.2）的原始回显。

## 跑法与前置

本机需要 Go 1.24+ 与 Docker；远程验证环境是 Ubuntu 24.04 / Go 1.24.5 / Docker 29.10.2。

```bash
cd vote && go run .                                  # 逐票判定表
cd ../figure8 && go run .                            # 图 8 完整时序
cd .. && PREFIX=luban217l bash production/run.sh | tee raw/local-production.txt
```

远程复跑（只新建自有网络与容器，不删除任何既有对象）：

```bash
ssh root@HOST 'PREFIX=luban217r bash -s' < production/run.sh > raw/remote-production.txt 2>&1
ssh root@HOST 'mkdir -p /tmp/luban217-vote /tmp/luban217-figure8' && \
  ssh root@HOST 'cat > /tmp/luban217-vote/main.go' < vote/main.go && \
  ssh root@HOST 'cat > /tmp/luban217-vote/go.mod' < vote/go.mod && \
  ssh root@HOST 'cd /tmp/luban217-vote && go vet ./... && go run .' > raw/remote-vote.txt 2>&1
# figure8 同理
```

## 真实输出

- `vote/`：`raw/local-vote.txt` 与 `raw/remote-vote.txt` **逐字一致**（diff MATCH）。关键两行：原稿错误版 `[1,3,3]` 投 `[1,2]` → `false`；论文正确版 `[1]` 投 `[1,2]` → `true`——这一行就是原稿逻辑错误的证据。
- `figure8/`：`raw/local-figure8.txt` 与 `raw/remote-figure8.txt` **逐字一致**（diff MATCH）。(b) S5 以 3/5 当选只写自己、`(c)` S1 以 4/5 当选、`(d)` S5 以 4/5 当选并覆盖 term-2 条目，每步票数与正文手算对得上。
- 生产版 `raw/local-production.txt` 与 `raw/remote-production.txt`：节点 ID、时间戳、容器名与具体 index/term 数值两端不同，结论一致——
  1. 稳态写 `order/7=paid-99` 线性一致读回 `paid-99`；
  2. kill leader 后新 leader term 从 2→3，`order/7` 仍读到 `paid-99`（leader 完整性）；
  3. 三节点 `RAFT TERM`/`RAFT INDEX` 收敛一致（日志匹配的结果）；
  4. 只剩 1/3 节点时 `context deadline exceeded`（rc=1），恢复后可写、旧 key 不变（相交保护 + 可退）；
  5. 隔离节点 index=17 落后于健康两节点的 18 且报 `no leader`，回归后三节点对齐、读到隔离期写入的 `order/9`（日志匹配修复）。

## 浮动说明

- 节点 ID 由 etcd 启动时生成，每次新建集群都不同；切主后的具体 term/index 取决于发生几次选举；正文只引用「term 递增」「index 收敛」「旧 key 不变」这类结论列，不引用具体数值。
- 生产版脚本用 `PREFIX` 区分本机（`luban217l`）与远程（`luban217r`），两端容器并存互不干扰；脚本只创建自有容器与网络，不删除任何既有对象。
