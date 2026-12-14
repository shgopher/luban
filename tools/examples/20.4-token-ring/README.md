# 20.4 令牌环互斥 · 示例区

对应节：[20.4 令牌环互斥](../../../v2/L1-分布式原理/20-分布式互斥/20.4-令牌环互斥.md)

两层演示同一条主线：**令牌只有一份，环单向传；一次进入只发 1 条消息，但等待跳数随 N 线性增长；
重建令牌必须唯一权威 + 纪元 fencing**。

- `principle/`：纯 Go，无任何外部组件。固定种子的 LCG 生成请求序列，手算与实测对齐。
- `production/`：Redis 7.4.1 容器 + Go 标准库手写 RESP 客户端；环成员、令牌、纪元、日志都在 Redis 里，
  进入与重建各是一条 EVAL 原子脚本。含令牌丢失、旧令牌重放、降级三条失败路径与 dry-run / restore 可退。
- `raw/`：本机与远程 Linux 的真实回显（`local-*.txt` / `remote-*.txt`）。

## 跑法

前置：Go ≥ 1.21；Docker（生产版用 redis:7.4.1，映射 16379→6379）。

```sh
# 原理版
cd principle && GO111MODULE=off go run main.go && go vet ./...

# 生产版：先起容器（只创建，不删除任何既有对象）
docker run --rm -d --name luban204-redis-local -p 16379:6379 redis:7.4.1
cd production && REDIS_PORT=16379 sh run.sh && go vet ./...
```

远程只写自有目录 `/tmp/luban204-tokenring-20261213/`，复制同样两份源码，起 `luban204-redis-remote`
容器（端口同为 16379），回显拷回 `raw/remote-*.txt`。**未删除远程任何容器、镜像、文件或数据**；
用户提供的口令未使用、未落盘，连接走既有 SSH 公钥。

## 真实输出

原理版（本机 Go 1.27.1 darwin/arm64 与远程 Go 1.24.5 linux/amd64 **逐字一致**）：

```text
== 令牌环互斥·原理版（纯 Go，无网络） ==
规则：一次进入 = 令牌沿环走到请求者，发 1 条消息；跳数 = 经过的节点间隔数
N=3   理论均值=(N-1)/2=1.00 实测均值=1.00 最坏=2 消息/次=1
N=5   理论均值=(N-1)/2=2.00 实测均值=2.00 最坏=4 消息/次=1
N=10  理论均值=(N-1)/2=4.50 实测均值=4.50 最坏=9 消息/次=1
N=50  理论均值=(N-1)/2=24.50 实测均值=24.42 最坏=49 消息/次=1
手算 N=5：距离只可能是 0/1/2/3/4，均值 (0+1+2+3+4)/5=2.00
```

生产版（除首行环境标注外，本机与远程**逐字一致**）：

```text
== 生产版 · go version go1.27.1 darwin/arm64 · Redis 7.4.1 · 端口 16379 ==
-- 场景 1：正常轮转三次 --
READY ring=A,B,C token=A:1 epoch=1 mode=ring
rc=0
enter id=A epoch=1 note=q1 -> ENTER_OK:holder=B:epoch=1
rc=0
enter id=A epoch=1 note=q2 -> NOT_YOUR_TURN:B
rc=3
enter id=B epoch=1 note=q2 -> ENTER_OK:holder=C:epoch=1
rc=0
enter id=C epoch=1 note=q3 -> ENTER_OK:holder=A:epoch=1
rc=0
-- 场景 2：令牌丢失 → 停摆 → 唯一重建 --
FAULT token=missing（模拟持有者崩溃，令牌没能传出去）
rc=0
enter id=A epoch=1 note=q4 -> NO_TOKEN
rc=3
recover -> RECOVERED:holder=A:epoch=2
rc=0
enter id=A epoch=1 note=replay-old-token -> STALE_EPOCH:have=2 want=1
rc=3
-- 场景 3：新纪元继续；降级与恢复 --
enter id=A epoch=2 note=q4 -> ENTER_OK:holder=B:epoch=2
rc=0
DEGRADED mode=central token=CENTRAL:0（互斥改由集中式协调者授权）
rc=0
enter id=B epoch=2 note=q5 -> DEGRADED_CENTRAL
rc=3
RESTORED mode=ring token=A:2
rc=0
token=A:2 epoch=2 mode=ring ring=A|B|C
log: q1 @A->B epoch=1
log: q2 @B->C epoch=1
log: q3 @C->A epoch=1
log: q4 @A->B epoch=2
rc=0
-- 场景 4：可退与失败路径 --
DRY-CFG 不写 Redis，仅打印将要使用的配置：
  ring=luban204:ring token=luban204:token epoch=luban204:epoch log=luban204:log lock=luban204:recovering
  Redis=7.4.1 DB=0；ENTER/RECOVER 均为 EVAL 原子脚本；降级写 mode=central
rc=0
ERR 连接 Redis 失败（127.0.0.1:1）：dial tcp 127.0.0.1:1: connect: connection refused
rc=2
```

退出码：`0` 成功；`2` 基础设施故障（连不上 Redis）；`3` 业务拒绝（不是你的轮次、令牌丢失、纪元过期、已降级）。
`-mode dry-run` 不连库、不写键；`-mode degrade` 切集中式协调者，`-mode restore` 切回环，二者都是可逆动作。

## 浮动说明

- 理论均值 `(N−1)/2` 是精确值；实测来自固定种子 20261213 的 20 万次请求，N=50 时 24.42 与 24.50 的差距
  来自伪随机序列的有限样本偏差，**不是公式误差**。种子和轮数写死在源码里，两端重跑数字不变。
- 每跳 1ms 是正文中用来换算的假设值，不是实测网络时延；文中已写明它是假设。
- 生产版用 3 个成员（A/B/C）而不是 50 个，是为了让回显可读；公式与原理版共用，正文已写明这一点。
- Redis 键全部以 `luban204:` 开头；`init` 只清这些自有键，不动同库其他数据。
