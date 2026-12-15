# 8.16 DHCP 与 PXE · 示例区

对应节：[8.16 DHCP 与 PXE：地址租约与网络启动](../../../v2/L0-运行时底座/8-网络/8.16-DHCP与PXE.md)。

两件交付物：**原理版**（纯 Go，租约四笔账，不联网）与**生产版**（远程 Ubuntu 真跑 isc-dhcp-server，抓四包 + 租约 + PXE option + 失败路径），并列重要。

## 原理版：`principle/main.go`

不联网、不取时间、不用随机数。`go run .` 直接跑，演示四笔确定性账：

1. 同网段判定：IP 与掩码按位与判断目标直投还是交网关，含「没配网关 → 包发不出去」。
2. DHCP 四包：Discover/Offer/Request/ACK 的源目的地址与携带内容。
3. 租期与续租：固定租期 21600 秒，T1=10800（1/2 单播续租）、T2=18900（7/8 广播）。
4. PXE 引路：从配置解析 `next-server` 与 `filename`，演示只配前者会卡在引导。

跑法：

```bash
cd principle
go run .          # 或 go vet ./...
```

真实输出见 `raw/principle-local.txt`（本机 go1.27.1 / darwin arm64）与 `raw/principle-remote.txt`（远程 go1.24.5 / linux amd64）。两端逐字一致，sha1 均为 `a16a260085dd50d550d2788474ece6707da9631a`。

## 生产版：`production/prod_run.sh`

远程 Ubuntu 24.04.1 / 内核 6.8.0-48 / isc-dhcpd 4.4.3-P1 / iproute2 6.1.0 真跑。用一个 server netns + 一个 client netns，veth 相连成隔离二层网段 `192.168.1.0/24`；服务端跑 dhcpd，客户端跑 dhclient，tcpdump 抓真实四包。所有对象带 `luban816` 前缀。

跑法（需 root）：

```bash
bash production/prod_run.sh
```

验证的步骤（真实回显见 `raw/prod-run.txt`，原始抓包见 `raw/prod-*.txt`）：

1. 环境：dhcpd 4.4.3-P1，iproute2 6.1.0。
2. **失败路径一**：`range` 拼成 `rang` → `line 7: semicolon expected.` 并指到出错行。
3. 好配置语法校验：`dhcpd -t` 通过，exit=0。
4. 起 dhcpd：`Listening on LPF/luban816s/…/192.168.1.0/24`，监听 UDP 67。
5. 四包真实回显：dhclient 依次 `DHCPDISCOVER → DHCPOFFER of 192.168.1.240 → DHCPREQUEST → DHCPACK → bound to 192.168.1.240 -- renewal in 52 seconds`；tcpdump 按序抓到 `Discover / Offer / Request / ACK` 四个 DHCP-Message。
6. 租约文件：`lease 192.168.1.240 { … ends 2 2026/12/15 04:01:02; binding state active; hardware ethernet … }`。
7. 客户端地址：`inet 192.168.1.240/24 … scope global dynamic luban816c`。
8. PXE option：配置里 `next-server 192.168.1.180;`（去哪取文件）与 `filename "pxelinux.0";`（取哪个文件）随 ACK 下发。
9. **失败路径二**：停掉 dhcpd 后客户端只有 Discover/Request、tcpdump 里 Offer 计数 0（服务端不在，拿不到地址）。
10. **可退**：删除自建 netns（残留为空）、apparmor profile 恢复（计数回到 1）、删除自建配置。

### 条件说明与浮动

- isc-dhcp-server 受 AppArmor profile `/usr/sbin/dhcpd` 约束，会拦它写自建租约；脚本在实验期间**临时卸载该 profile、结尾立即恢复**（不改 profile 文件），因此需要在有 AppArmor 的 Ubuntu 上以 root 跑。无 AppArmor 的系统卸载命令会静默失败，不影响实验。
- 租期设 120 秒而非默认的 21600，是为了在几秒内看到 `renewal in 52 seconds`（T1≈60 秒，dhclient 有随机提前量），无需等 3 小时；T1=1/2 的规则在原理版里用固定整数验证。
- 租约的 `ends` 时间、veth 的 MAC、`xid`、renewal 的秒数每次会漂；判据是「四包顺序、地址落在 range 内、Offer 计数为 0」这类结构事实，不是具体数值。
- 若主机已有其他 `luban816*` 对象，脚本开头只清理同名前缀，不碰别人的实验；系统租约文件 `/var/lib/dhcp/dhcpd.leases` 全程未改。

远程只用密钥登录（BatchMode），口令未使用、未落盘。只创建 `/root/luban816-verify-20261215/` 与 `luban816*` 前缀的 netns/veth；apparmor profile 已恢复原状；未删除远程任何既有内容。
