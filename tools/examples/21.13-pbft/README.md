# 21.13 PBFT：quorum 相交、三阶段与视图切换（可运行复现）

对应正文：[21.13 PBFT](../../../v2/L1-分布式原理/21-共识与选主/21.13-PBFT.md)

目录里有两层演示，彼此独立：

- **原理版**：`main.go`，纯 Go、无网络、无随机数，穷举 quorum 交集并算三阶段状态账。
- **生产版**：`production/`，四个真 HTTP 进程 + HMAC-SHA256 签名，跑正常路径、equivocation、水位线拒绝、quorum 不足停服与视图切换。

## 原理版：跑法与真实回显

```bash
cd tools/examples/21.13-pbft
go run .
go vet ./...
```

真实回显保存在 `raw/principle-raw.txt`（本机 macOS / Apple M1 / Go 1.27.1）与
`raw/principle-raw-remote.txt`（Ubuntu 24.04.1 / Go 1.24.5，远程服务器），两端逐字一致：

```text
=== 任意两个 quorum 的最小交集（穷举所有集合对）===
n    q    最小交集       可不相交       场景
4    3    2          false      任意两组必相交
7    5    3          false      任意两组必相交
4    2    0          true       反例 [0 1] 与 [2 3] 完全不相交
3    2    1          false      任意两组必相交

=== 三阶段状态账（n=4, f=1, req=pay-7, d=fab5356d）===
阶段        证据门槛                      推进后的状态
pre-prepare  主给出 (v=1, seq=7, d)            assigned：序号 7 临时绑定 d
prepare      自己 + 2f=2 份同 (v,seq,d)         prepared：本视图内不再是别的值
commit       自己 + 2f=2 份同 (v,seq,d)         committed-local：可以执行并回复
reply        client 收到 f+1=2 份相同回复          done：至少一份来自诚实副本
反例           seq=8 收到 dA 与 dB 两个值           equivocation 已识别，不提交

=== 视图切换：旧 commit 与新 view-change 的交集 ===
n=4 f=1：commit quorum=[0 1 2]，view-change quorum=[1 2 3]，交集=[1 2]
(2f+1)+(2f+1)-(3f+1)=2，其中至多 1 个作恶，至少 1 个诚实
结论：新主必然看到 pay-7 的 commit 证据，new-view 重放它
```

完整消息数表见 `raw/principle-raw.txt`：n=4 / 7 / 10 分别为 28 / 91 / 190 条，不含签名、重传、checkpoint 与 new-view。

## 生产版：四个真 HTTP 进程

前置：Go 1.22+、curl；端口从 `PORT_BASE`（默认 58310）连续占用 4 个；本机回环地址，无需外部网络。

```bash
cd tools/examples/21.13-pbft/production
go vet ./...
bash run.sh                 # 本机四进程
PORT_BASE=59310 bash run.sh # 换端口即可重跑
```

`run.sh` 先打印预检（`go run . check`），再启动 4 个 **独立进程** 的 HTTP 节点，预检完成后由客户端驱动五组场景；退出时只回收脚本自己启动的 PID。
完整真实回显在 `raw/production-raw-local.txt`、`raw/production-raw-local-rerun.txt`、`raw/production-raw-remote.txt`。
本机与远程除首行 `port_base` 外逐字一致（远程 Go 1.24.5，本机 Go 1.27.1）。

关键片段：

```text
client -> primary /request seq=7 -> HTTP 200 {"ok":true,"node":0,"view":1,"seq":7,"digest":"fab5356d","state":"request accepted"}
node 0 /state -> HTTP 200 {"ok":true,"node":0,"view":1,"seq":0,"state":"executed:1:7=fab5356d;conflict:"}
node 1 /state -> HTTP 200 {"ok":true,"node":1,"view":1,"seq":0,"state":"executed:1:7=fab5356d;conflict:"}
node 2 /state -> HTTP 200 {"ok":true,"node":2,"view":1,"seq":0,"state":"executed:1:7=fab5356d;conflict:"}
node 3 /state -> HTTP 200 {"ok":true,"node":3,"view":1,"seq":0,"state":"executed:1:7=fab5356d;conflict:"}

node 2 -> node 3 prepare dB -> HTTP 409 {"ok":false,"node":3,"view":1,"seq":8,"state":"conflict","message":"equivocation detected"}
client -> primary /request seq=500 -> HTTP 400 {"ok":false,"node":0,"view":0,"seq":0,"state":"rejected","message":"seq outside watermark"}
node 1 /view-change sources=[1,2] -> HTTP 409 {"ok":false,"node":1,"view":1,"seq":0,"state":"stopped","message":"quorum insufficient; no new view"}
node 1 /view-change sources=[1,2,3] -> HTTP 200 {"ok":true,"node":1,"view":2,"seq":0,"state":"new-view installed","message":"replayed 1 entries"}
```

## 假设与边界（必须读）

- 原理版只做组合数学与状态账，不模拟真实消息时序和签名校验。
- 生产版实现 PBFT 关键路径的证据门槛与拒绝路径；**没有**持久化 checkpoint、签名密钥轮换、消息重传、流控、客户端重试去重。它不是可直接替代 BFT-SMaRt / CometBFT 的生产库。
- 生产版用共享 HMAC 密钥模拟“消息认证”；真实部署要用每节点独立私钥 / 证书，并处理轮换期双密钥并存。
- `view-change` 由客户端把 `sources` 与证据交给新主，省去了超时触发与 gossip；这是为了让门槛与结果可复跑，不是完整协议实现。
- 消息数按“每个副本向其他所有副本广播”计，不含重传、检查点与 new-view。
