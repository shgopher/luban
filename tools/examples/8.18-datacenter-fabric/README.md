# 8.18 数据中心网络：从三层到叶脊 — 示例区

对应正文：[8.18 数据中心网络：从三层到叶脊](../../../v2/L0-运行时底座/8-网络/8.18-数据中心网络-从三层到叶脊.md)

两层演示，输入固定、输出可复跑：

- **原理版** `principle/main.go`：纯 Go、无外部依赖，把「STP 剪树 vs ECMP 双活」「加 spine 摊开等价路径」「收敛比」算成三笔可手算的账。`go run main.go` 直接跑。
- **生产版** `production/run.sh`：在真实 Linux 上用隔离 network namespace 复现 LACP bond 断一根 slave、ECMP 双 nexthop 断一条回退，全部自建自清，结尾删除本脚本的 `lns818fabric`，不碰宿主机既有网络。

## 跑法与前置

```bash
# 原理版：任意装了 Go 的机器
cd principle && go vet main.go && go run main.go

# 生产版：Linux + iproute2 + root（脚本自己建/删 netns，需 CAP_NET_ADMIN）
cd production && bash -n run.sh && sudo bash run.sh
```

生产版依赖：`ip`（iproute2）、`/proc/net/bonding`（内核 bonding 模块）、`uname`、`grep`。bonding 模块若未加载，脚本第一段会读不到 `/proc/net/bonding/bond818`，此时先 `sudo modprobe bonding`。ECMP 段不依赖 bonding。

## 真实输出

- `raw/local-principle.txt`：本机 Go 1.27.1 / darwin arm64
- `raw/remote-principle.txt`：远程 Ubuntu 24.04.1 / Go 1.24.5 / linux amd64
- `raw/remote-all.txt`：远程生产版 run.sh 全量回显（bond MII up/down、ECMP route get、回退）

两版原理账逐字一致 sha1 `6e20faf08f39f75d6afe81c6b2e1e2d2c1f0f11a`（`diff` 为空）：
STP 把 8 股流全压在 p0、p1 空着；ECMP 摊成 p0=3 / p1=5；2/4 条路径分布；收敛比 2 条 6:1 → 4 条 3:1 → 12 条 1:1。

生产版关键回显（远程真跑）：

- LACP bond 802.3ad、layer3+4 哈希，两 slave 都 `MII Status: up`；断开 `s818b` 后 `MII Status: down`、`Link Failure Count: 1`，恢复后回 `up`。
- ECMP 默认路由两条 nexthop（10.81.0.1 / 10.81.1.1）；同目的 8.8.8.8，源 10.81.0.2 走 e818a、源 10.81.1.2 走 e818b；断开 e818b 后流量回退到 e818a。
- 结尾 `已清理，lns818fabric 不存在`。

## 浮动说明

- 原理版哈希用「源末字节 XOR 目的末字节」，是为手算简化的教学哈希；真实交换机按五元组哈希，分摊会更均匀。输出固定，不漂。
- 生产版 `route get` 选哪条 nexthop 由内核哈希决定，换源地址结果会变；文中只断言「两条路径都可达、断一条能回退」，不断言某个固定源必走某条（除脚本里已实跑的那两条）。
- MAC 地址、System MAC、`uid` 等由环境生成，正文不引用其具体值。
