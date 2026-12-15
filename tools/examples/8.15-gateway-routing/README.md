# 8.15 网关与路由 · 示例区

对应节：[8.15 网关与路由：一跳一跳怎么走到对端](../../../v2/L0-运行时底座/8-网络/8.15-网关与路由协议.md)。

两件交付物：**原理版**（纯 Go，账本演示，不联网）与**生产版**（Linux netns + veth 真跑路由表与策略路由），并列重要。

## 原理版：`principle/main.go`

不联网、不取时间、不用随机数。`go run main.go` 直接跑，演示四笔确定性账：

1. 同网段判定：IP 与掩码按位与，相等即同网段 → ARP 问目标；否则问网关。
2. 转发网关：三段里目的 IP 始终 `192.168.4.101`，目的 MAC 每段换。
3. NAT 网关：两侧地址撞车，源 IP 在网关被改写并留下映射。
4. 坏消息计数到无穷：A—B—C—D 四台，D 挂后 A/B 距离逐轮 +1，直到超过 15 才判不可达。

跑法：

```bash
cd principle
go run main.go       # 或 go vet ./...
```

真实输出见 `raw/principle-local.txt`（本机 go1.27.1 / darwin arm64）与 `raw/principle-remote.txt`（远程 go1.24.5 / linux amd64）。两端逐字一致，sha1 均为 `4e1bbf1fadbfcfd5113b38d3c3cf045c2abc9964`。

## 生产版：`production/prod_run.sh`

远程 Ubuntu 24.04.1 / 内核 6.8.0-48 / iproute2 6.1.0 真跑。用两台主机 netns + 一台网关 netns，veth 相连，两段网段 `10.1.1.0/24` 与 `10.2.2.0/24`。全部对象用独立前缀 `815`，脚本开头清理自己上次的残留、结尾删除自己建的 netns/veth 并移除 `rt_tables` 里自己加的 `200 fast` 行，不碰任何既有对象。

跑法（需 root）：

```bash
bash production/prod_run.sh
```

验证的九步（真实回显见 `raw/prod-run.txt`）：

1. 环境：`ip -V` = iproute2 6.1.0。
2. 配 IP 自动生成直连路由：`10.1.1.0/24 dev 815a0 proto kernel scope link src 10.1.1.10`。
3. **失败路径一**：只配 IP 不配网关，跨网段 ping → `ping: connect: Network is unreachable`，exit=2。
4. 配默认网关后：`default via 10.1.1.1 dev 815a0`，ping h2 两包全通 0% loss。
5. `ip route get`：跨网段 `via 10.1.1.1`，同网段 `10.1.1.99` 无 via 直连。
6. ARP 表只有网关 `10.1.1.1 lladdr … REACHABLE`，没有 h2 —— 证明跨网段 ARP 问的是网关。
7. **失败路径二**：网关配成别的网段 `10.9.9.1` → `Error: Nexthop has invalid gateway.`
8. 策略路由：`ip rule ls` 里 `32765: from 10.1.1.10 lookup fast` 先于 main 匹配；`ip route get` 回显 `table fast`。
9. **可退**：剩余 815 netns = 0，自建对象全部清理。

### 浮动说明

- veth 的 MAC（如 `b6:f2:cf:13:13:f3`）由内核每次建接口时生成，重跑会变；判据是"邻居表里只出现网关、不出现目标"，不是具体 MAC 值。
- ping 的 `time=` 与 `mdev=` 每次会漂；判据是丢包率 0% 与 exit 码。
- 网关 netns 需要先 `sysctl -w net.ipv4.ip_forward=1` 才能转发，脚本已内建。

远程只用密钥登录（BatchMode），口令未使用、未落盘。只创建 `/root/luban815-verify-20261214/` 与 `815*` 前缀的 netns/veth，未删除远程任何既有对象。
