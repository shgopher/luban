# 23.4 向量时钟：可复跑的原理版与生产版

对应正文：[23.4 向量时钟](../../../v2/L1-分布式原理/23-时间、顺序与因果/23.4-向量时钟.md)

## 原理版：三条更新规则 + 一套比较规则

环境：本机 macOS arm64 / Go 1.27.1，`go.mod` 钉 `go 1.24`，无第三方依赖，只用 `[]int` 切片。

```bash
cd tools/examples/23.4-vector-clock/principle
go run .        # 事件向量 + 比较结果
go vet ./...
```

真实回显见 [`raw/local-principle-2026-12-13.txt`](raw/local-principle-2026-12-13.txt)。完整源码在 [`main.go`](principle/main.go)。

这里用三节点 `p1/p2/p3`：`p1` 上发生 a、b；b 把向量发给 `p2` 产生 c、d；`p3` 独立产生 e。事件向量与正文表格逐项对齐：

| 事件 | 向量 | 怎么来的 |
|---|---|---|
| a | `[1 0 0]` | p1 本地事件，第 0 位 +1 |
| b | `[2 0 0]` | p1 再一个本地事件，第 0 位再 +1 |
| c | `[2 1 0]` | p2 收到 `[2,0,0]`：逐分量取 max 得 `[2,0,0]`，再第 1 位 +1 |
| d | `[2 2 0]` | p2 本地事件，第 1 位 +1 |
| e | `[0 0 1]` | p3 独立本地事件，第 2 位 +1 |

比较结果：`b→c` 成立、`a∥e` 并发、`d∥e` 并发、`c→d` 成立、`d→c` 不成立。手算与代码输出一致。

## 生产版：MySQL 8.0.46 里的多主并发写冲突检测

环境：本机 macOS arm64 / Go 1.27.1（交叉编译 `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`）与本机 Docker 29.9.2 / `mysql:8.0.46`；宿主端口 13354，库 `lab234`，表 `vc234_doc`。

> 远程交叉验证：用户提供的远程服务器（root@189.24.91.75）一度因内存耗尽（available 约 131Mi）导致 sshd banner 交换超时，恢复后（available 约 455Mi）完成交叉验证：复用 `luban249-mysql` 的 MySQL 8.0.46（宿主端口 13349），在自建 `lab234.vc234_doc` 上把生产版全部场景与两条失败路径重跑一遍。远程原理版与本机逐字 `diff` MATCH，生产版核心结论（库内/请求向量、四类判定、rc、show 值）逐字 MATCH。远程只创建了自己的库表与 `/tmp/luban234-remote/`，未删改任何既有对象；口令由环境变量注入，未写入源码、回显或仓库。

DSN 由环境变量 `VC_DSN` 注入，口令不写进源码、不入库。命令形态：

```bash
export VC_DSN='root:<口令>@tcp(127.0.0.1:13354)/lab234'
cd tools/examples/23.4-vector-clock/production
go build -o vc .
./vc reset                              # 初始化 cart:sku1 = {} [0,0,0]
./vc write '{"sku1":"A by p1"}' 1 0 0   # 因果写，接受
./vc write '{"sku1":"B by p2"}' 1 1 0   # 因果写，接受
./vc write '{"sku1":"dup"}' 1 1 0       # 幂等，不重写
./vc write '{"sku1":"stale p1"}' 1 0 0  # stale，rc=3
./vc write '{"sku1":"C by p3"}' 0 0 1   # 并发冲突，rc=4
./vc show
./vc write '{"sku1":"dryrun"}' 1 1 1 dry  # 演练，不落库
./vc show
```

- 完整源码：[`production/main.go`](production/main.go)
- 本机正常 / 冲突 / 幂等 / 可退回显：[`raw/local-production-2026-12-13.txt`](raw/local-production-2026-12-13.txt)
- 本机三条失败路径回显：[`raw/local-production-failures-2026-12-13.txt`](raw/local-production-failures-2026-12-13.txt)
- 远程全场景回显：[`raw/remote-production-2026-12-13.txt`](raw/remote-production-2026-12-13.txt)
- 远程原理版回显：[`raw/remote-principle-2026-12-13.txt`](raw/remote-principle-2026-12-13.txt)

真实结果：

| 场景 | 库内 → 请求 | 结果 | rc |
|---|---|---|---|
| 因果写 | `[0,0,0]` → `[1,0,0]` | 接受覆盖 | 0 |
| 因果写 | `[1,0,0]` → `[1,1,0]` | 接受覆盖 | 0 |
| 幂等 | `[1,1,0]` → `[1,1,0]` | 不重写 | 0 |
| stale | `[1,1,0]` → `[1,0,0]` | 拒绝 | 3 |
| 并发冲突 | `[1,1,0]` → `[0,0,1]` | 拒绝，要求合并 | 4 |
| dry-run | `[1,1,0]` → `[1,1,1]` | 演练不落库 | 0 |

三条失败路径：缺 `VC_DSN`（rc=2）、端口拒连 `127.0.0.1:1`（rc=2）、口令错误 Error 1045（rc=2）。可退：`dry` 参数只比较不落库；`reset` 把实验行复位到 `[0,0,0]`。

**浮动说明**：回显中的 IP `192.168.65.1`（Docker 网桥地址）随环境变化；四个整数向量、rc 与结论是确定的，不漂。

## 登记

本目录已在 [`../README.md`](../README.md) 与两处 `_luban/index.tsv` 登记。
