# 8.19 Overlay 与隧道：示例区

对应节：[8.19 Overlay 与隧道：GRE、VXLAN、VPN](../../../v2/L0-运行时底座/8-网络/8.19-Overlay与隧道-GRE-VXLAN-VPN.md)。

两层演示彼此独立：原理版只操作字节，不依赖内核；生产版只操作 Linux 网络命名空间和 `iproute2`，不复用原理版代码。

## 原理版：VNI 写进 8 字节头，再读回来

```bash
cd principle
GO111MODULE=off go run main.go
GO111MODULE=off go vet main.go
```

真实输出（`principle/local-principle.txt` / `principle/remote-principle.txt`，两端逐字一致，sha1 `12f4dc6a2f5ca931c1d2a699e7c65eb7a36b7944`）：

```text
packet = 08 00 00 00 00 00 65 00 74 65 6e 61 6e 74 3d 34 32 3a 68 65 6c 6c 6f
VNI = 101, payload = tenant=42:hello
VXLAN 8B header: flags=0x08 VNI=0x000065 reserved=0x00
overhead(B): GRE=24, GRE+key=28, VXLAN=50
networks=10: GRE tunnels=45, VXLAN VTEPs=10
```

本地 Go 1.27.1/darwin 与远程 Ubuntu 24.04.1 / Go 1.24.5/linux 各跑一遍，输出逐字一致。固定输入：`VNI=101`、`payload=tenant=42:hello`、网络数 `10`；不会漂。

## 生产版：Linux netns + iproute2 真隧道

在 root 的 Linux 主机上执行（示例中为远程 Ubuntu 24.04.1、内核 6.8.0-48、iproute2 6.1.0）：

```bash
bash production/run.sh
```

脚本只创建并清理自己命名的 `l819a` / `l819b` 两个网络命名空间，以及其中的 `v819a`/`v819b`、`gre819`、`vx819`；不碰其他命名空间、路由、文件或容器。退出时清理自建命名空间。可以在 `ENV` 一节的 `uname -sr` 确认环境。

真实输出存于 `raw/prod-remote.txt`，六段账：

- `UNDERLAY`：veth 两端 `172.19.0.1/30 ↔ 172.19.0.2/30`，2 发 2 收，0% 丢包。
- `GRE`：`ip tunnel add ... mode gre`，隧道地址 `10.19.1.1/30 ↔ 10.19.1.2/30`，0% 丢包。
- `VXLAN`：`vxlan id 101 dstport 4789`，隧道地址 `10.19.2.1/30 ↔ 10.19.2.2/30`，0% 丢包；`mtu 1450`（1500−50），FDB 里 `00:00:00:00:00:00 dst 172.19.0.2 via v819a self permanent`。
- `CAPTURE`：同一根 veth 上抓到 `GREv0, length 88: IP 10.19.1.1 > 10.19.1.2: ICMP echo request` 与 `172.19.0.1.60424 > 172.19.0.2.4789: VXLAN, flags [I] (0x08), vni 101`——外层地址与内层地址同时可见。抓包输出去掉时间戳，别的数据一字未改。
- 失败路径一：把对端 VNI 改成 102，`100% packet loss`；回滚 101 并 `ip neigh flush` 后恢复 0% 丢包。
- 失败路径二：删掉源端 FDB 的 `dst 172.19.0.2` 条目，`100% packet loss`；补回同一条并 flush 邻居表后恢复 0% 丢包。

浮动说明：ping 的 RTT、tcpdump 的源 UDP 端口、接口 MAC、ICMP `id` 每次运行都不同；丢包率、VNI、MTU、头部字节、`45 / 10` 的账固定。脚本用 `set -eu`，在 `CMD` 失败时退出；没有依赖 Docker。

## 未验证的边界

- 内核态 **OVS 流表**（Table 0/1/3/10/20/21）和 **IPsec/MPLS 数据面**未在本机或远程跑起来，正文只给配置语义与排障顺序，不贴假回显。
- IGMP 组播自动学习只在原理层给出五步时序；示例用静态 `remote` + FDB 替代，正文已标这一差异。
