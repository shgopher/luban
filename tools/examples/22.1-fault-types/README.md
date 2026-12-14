# 22.1 故障类型：可跑的两层演示

对应正文：[22.1 故障类型](../../v2/L1-分布式原理/22-故障模型与理论边界/22.1-故障类型.md)。

两层用同一组输入：请求 `id=7`、真值 `v=1`、崩溃 `f=1` / 拜占庭 `f=1`。原理版只算账，生产版把同样的账放到真实 HTTP 与真进程上跑。

## 原理版

```sh
cd principle && go run .
```

输出四笔账：

1. 崩溃模型多数派：`n=3..7`，`q=n/2+1`，`2q>n` 恒成立；
2. 拜占庭模型：`f=0..3`，`n=3f+1`、`q=2f+1`，交集下界 `2q-n=f+1`；
3. 五类故障下同一个 `id=7` 的重试轨迹与去重后写入次数（全部为 1，唯独拜占庭单节点写入伪造值 `v=2`）；
4. 三点读 `[v=1, v=1, v=2]` 的多数表决得 `v=1`，单点读 C 得 `v=2`。

真实回显：[`raw/principle-local.txt`](raw/principle-local.txt)（本机 Go 1.27.1 / darwin/arm64）、[`raw/principle-remote.txt`](raw/principle-remote.txt)（远程 Go 1.24.5 / Linux 6.8 / amd64），逐字一致。

## 生产版

```sh
cd production && sh run.sh
```

脚本只启动自己的四个进程（端口 56221–56224），结束时只关闭这四个进程：

- A（56221）正常节点；
- B（56222）正常节点；
- C（56223）`-byz`：被攻陷节点，`/read` 返回伪造值 `v=2`；
- D（56224）正常节点，用于演示 crash-stop（客户端看到 `eof`）。

客户端用例：

| 用例 | 命令 | 真实结果 |
|---|---|---|
| 崩溃-停止 | `-case crash` | D 进程真退出 → 换 B 重试 HTTP 200，`writes=1` |
| 遗漏 | `-case omit` | 丢回执 HTTP 503 → 同 id 重传 HTTP 200 `writes=1` → 再传 `applied=false writes=1` |
| 时序 | `-case timing` | A 超过 200ms 截止 → B 重试成功 → 等 A 慢请求落库 `writes=1` → A 同 id 重写 `applied=false` |
| 拜占庭 | `-case byzantine` | 单点读 C 得 `v=2`；三点读 `v=1 / v=1 / v=2` → 多数表决 `v=1` |
| fencing | `-case stale` | 旧主 token=1 在 token=2 之后写 → HTTP 409 `fenced` |
| 相关故障 | `-case correlated` | 四节点全灭 → 四个端口全 `refused` |
| 可退 | `-case dryrun` | 不发任何请求，rc=0 |
| 失败 1 | `-case badport` | 端口 1 无监听 → `refused`，rc=2 |
| 失败 2 | `-case badfault` | 非法 fault 参数 → HTTP 400 `unknown fault: nope`，rc=3 |

真实回显：[`raw/production-local.txt`](raw/production-local.txt)、[`raw/production-remote.txt`](raw/production-remote.txt)，逐字一致。`go vet ./...` 本机与远程均为 0。

## 浮动说明

- 输出里的 `eof` / `timeout` / `refused` 由客户端把底层错误归一成固定词，避免不同系统的错误文案造成漂移。
- 端口占用时先改 `run.sh` 里的 56221–56224 与 `-ports` 参数；脚本不会终止别人的进程。
- `correlated` 用例会关掉本演示启动的四个节点，必须放在最后执行。
- 远程运行只用公钥认证；口令不写入任何文件。远程只创建 `/tmp/luban221-remote/`，未删除任何既有对象。
