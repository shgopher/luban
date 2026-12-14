# 21.6 Raft 日志复制：示例区

对应正文：[21.6 Raft 日志复制](../../v2/L1-分布式原理/21-共识与选主/21.6-Raft日志复制.md)。

- `principle/`：纯 Go 原理版，不依赖任何中间件。
- `production/run.sh`：真实 etcd 3.5.16 三节点生产版，只创建自有名字的网络与容器，不删除、不清理任何既有对象。
- `raw/`：本机与远程的原始回显。

## 跑法

```bash
cd principle && go vet ./... && go run .        # 五笔账
cd ../production && bash run.sh                 # 五场景，需本机 Docker 与 etcd 3.5.16 镜像
```

生产版用到的镜像钉死为 `quay.io/coreos/etcd:v3.5.16`；脚本检测到同名网络/容器存在时直接复用，可以重复跑。远程验证用公钥登录 `root@189.24.91.75`，只写 `/tmp/luban216-*-20261213/` 下自有目录，未删改任何既有对象。

## 真实输出

原理版（本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 逐字一致，见 `raw/local-principle.txt`、`raw/remote-principle.txt`）：

- 场景 A：`nextIndex=7→6→5→4→3`，停在 `prevLogIndex=2`（两边 term=1）后覆盖，修复后跟随者六条与 leader 逐项相同。
- 场景 B：`match=[6 6 6 4 3]` 得 `commitIndex=6` 可提交；`[6 5 4 3 2]` 得 4 但 term=2 被拦；`[6 6 5 5 4]` 得 5 可提交。
- 场景 C：同 index 同 term 不同命令 → 正确实现不可达。
- 场景 D：批 100×200B，RTT 1ms → 20.0000 MB/s；RTT 30ms → 0.6667 MB/s；批 1 条分别 0.2000 / 0.0067 MB/s。
- 场景 E：`(commitIndex,lastApplied)` 依次 `(2,0) (4,2) (4,4)`，始终满足 `lastApplied<=commitIndex`。

生产版（本机与远程回显见 `raw/local-production.txt`、`raw/remote-production.txt`）：

- 场景 1：三节点恰好一个 `leader=true`，`put order/42=paid-99 → OK`，读回 `paid-99`。
- 场景 2：停掉一个跟随者后两条写仍返回 OK；重启后 `raftIndex` 追平，旧键可读。
- 场景 3：只剩 1/3 节点，写入退出码 1，客户端报 `context deadline exceeded`。
- 场景 4：重启两台后 term 2→3、主节点换人，`order/44` 仍是 `paid-101`，`order/45` 写入恢复为 OK。
- 场景 5：只读核对，状态表恰好一个主，`order/42` 仍为 `paid-99`。

## 浮动说明

- 生产版哪个节点是主、`raftTerm` 与 `raftIndex` 的具体数值取决于启动轮次和网络，本机与远程不会逐字相同；判据是「恰好一个主、写成功、失败时拒绝、恢复后旧键不丢」。
- 原理版没有随机数与时间戳，两端逐字一致；改了输入就要重跑并同步正文数字。
- 集群实验会留下自有名字的容器和网络，不做删除；若要重跑一组干净数据，请换一组键名，不要清理既有对象。
