# 8.14 二层：ARP、交换机与 VLAN 示例区

对应正文：[8.14 二层：ARP、交换机与 VLAN](../../../v2/L0-运行时底座/8-网络/8.14-二层-ARP-交换机与VLAN.md)。

两层演示分开：原理版用固定输入在一个 Go 文件里走完 ARP、交换机学习、VLAN TAG 和 STP 比较；生产版在远程 Ubuntu 上只读观测真实 ARP 帧、邻居缓存、Linux bridge 转发表、VLAN 表与 STP 字段。两层用的不是同一组数据，正文已明确写「只对齐机制，不做逐字段对照」。

## 原理版：go run 就能跑

前置：Go 1.20+（本次本机 1.27.1 / darwin arm64，远程 1.24.5 / linux amd64）。无网络、无 root、无第三方依赖。

```bash
cd principle
GO111MODULE=off go run main.go
GO111MODULE=off go vet main.go
```

真实输出见 [`raw/principle-macos.txt`](raw/principle-macos.txt) 与 [`raw/principle-ubuntu.txt`](raw/principle-ubuntu.txt)。去掉远端多出的 `REMOTE_VET_OK` 行后，两端逐字一致。原理版源码 sha1 `2e1d5b1b91d80890afcb98a3cec4c8098d17efd7`；本机输出 sha1 `157f2a93507ee9151ca5c0a46a8121fd5a57e989`。

手算对账：

- ARP：`who-has` 广播 → `is-at` 单播 → 缓存写入 `10.0.0.2 → 02:00:00:00:00:02`。
- 交换机：目标 `02:00:00:00:00:02` 第一次不在表中 → 泛洪端口 2、3；从端口 2 学到后 → 只发端口 2。
- VLAN：`TAG=8100000a`，`TCI=0x000a`，`0x000a & 0x0fff = 10`，所以 VID 是 10。
- STP：三组 Priority Vector 从左到右比小，第一组 `[32768 0 10 1]` 胜出。

## 生产版：远程 Ubuntu 只读观测

前置：一台能 ssh 的 Ubuntu（本次 Ubuntu 24.04 / 内核 6.8.0-48-generic / iproute2 6.1.0 / tcpdump 4.99.4），`docker0` 已存在且有容器邻居。命令全文在 [`production/commands.sh`](production/commands.sh)，真实回显在 [`raw/production-ubuntu.txt`](raw/production-ubuntu.txt)，sha1 `b05e89be42ec41fbb74b974612da9a29ffa05ff6`。

```bash
# 使用用户已配置的公钥，不在脚本里放口令
ssh root@<your-host> 'sh /root/luban-8.14-review-20261214/production/commands.sh'
```

本次只创建 `/root/luban-8.14-review-20261214/` 及其中两个文件用于复跑；**未删除**远程服务器上的任何既有容器、镜像、文件、目录、数据或网络对象，也未修改接口、邻居缓存、转发表与 VLAN 配置。全部命令只读，可退动作就是停止阅读、不做任何回滚。

生产版证据点：

1. `tcpdump -i docker0 -nn -e -c 2 arp` 抓到 `da:a9:0e:ab:0d:fe > ff:ff:ff:ff:ff:ff, ethertype ARP (0x0806) ... who-has 172.17.0.254 tell 172.17.0.1`。
2. `ip neigh show dev docker0` 显示 `172.17.0.6 lladdr 5a:2a:56:e5:e5:cc STALE` 等真实缓存。
3. `bridge fdb show br docker0 | grep -v permanent` 显示 `f2:a7:b9:58:74:4a dev veth1182f2f master docker0`；`ip -d link show dev docker0` 给出 `ageing_time 30000`、`stp_state 0`、`priority 32768`、`bridge_id 8000.da:a9:e:ab:d:fe`、`vlan_protocol 802.1Q`、`vlan_default_pvid 1`。
4. `bridge vlan show br docker0` 显示真实端口只在 VLAN 1，且 `Egress Untagged`。
5. 失败路径一：`172.17.0.254` 不存在，`ping` 100% 丢包，`ip neigh show` 为 `INCOMPLETE`。
6. 失败路径二：把另一个 bridge 上的 `172.18.0.2` 当同网段，`ping` 100% 丢包，邻居项为 `INCOMPLETE`。

浮动说明：tcpdump 时间戳、容器 MAC、`bridge_id`、FDB 条目和邻居状态会随机器与重跑变化；正文只引用字段关系与命令输出形状，不把某个 MAC 或时间戳当固定值。
