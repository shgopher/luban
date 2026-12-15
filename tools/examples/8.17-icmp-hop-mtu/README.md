# 8.17 ICMP 与逐跳定位：示例区

对应节：[8.17 ICMP 与逐跳定位：ping、traceroute 与 MTU](../../../v2/L0-运行时底座/8-网络/8.17-ICMP与逐跳定位.md)。

## 跑法

原理版（固定输入，不需要 root 或 raw socket）：

```bash
cd tools/examples/8.17-icmp-hop-mtu/principle
go run main.go
```

生产版（需要 Linux 的 `ping` / `mtr` / `tracepath` / `tcpdump` / `nc` / `iptables`；脚本只发包与读取状态）：

```bash
# 在目标 Linux 机器上
mkdir -p /root/luban817-verify-20261215
scp production/run.sh root@<host>:/root/luban817-verify-20261215/run.sh
ssh root@<host> 'cd /root/luban817-verify-20261215 && bash run.sh'
```

前置：Linux 上有 `ip`、`ping`（iputils）、`mtr`、`tracepath`、`tcpdump`、`netcat`；不在 PATH 中就把缺失的工具装上，或删掉对应的取片段。脚本不安装软件、不改 MTU、不改防火墙，只在自建目录写抓包文件。

## 环境

| 环境 | Go | OS | 用途 |
|---|---|---|---|
| 本机 | go1.27.1 darwin/arm64 | macOS | 原理版 |
| 远程 | go1.24.5 linux/amd64 | Ubuntu 24.04.1 LTS，内核 6.8.0-48 | 原理版 + 生产版 |

远程只在自建目录 `/root/luban817-verify-20261215/` 写文件；登录用公钥，口令未落盘；没有删除远程任何内容。服务器为 `root@189.24.91.75`。

## 真实回显

- `raw/local-principle.txt`：本机 go1.27.1/darwin 运行原理版的输出。
- `raw/remote-principle.txt`：远程 go1.24.5/linux 运行同一份 `main.go` 的输出，逐字一致。
- `raw/remote-production.txt`：远程生产版全量回显，含环境、两组 ping、mtr/tracepath、DF 边界、tcpdump、无应答、TCP 探测与可退验证，共 88 行。

关键判据行：

```text
request head=08 00 05 A3 1A 2B 00 01 payload=693f9a80075bcd15
error  type=11 code=0 携带 原IP头=45 00 00 54 原正文前8B=1f9001bb00000001
ttl=19 from=223.5.5.5       type=3 code=3 reason=端口不可达，判定到达终点
pmtu=1500 payload-max=1472
ping: local error: message too long, mtu=1500
19.|-- 223.5.5.5       0.0%     1  136.2 136.2 136.2 136.2   0.0
```

## 浮动说明

- ping 的 `time=` 与 mtr 的 `Last/Avg` 每次都会漂；判据看“有没有回包、TTL/序号、RTT 的量级”，不看小数点后的数字。
- `tcpdump` 的时间戳、ICMP `id` 与抓包数量随运行变化；`id 2000` 只用于把请求和应答配成一组。
- 原理版把 MTU 阈值硬编码为生产机实测的 1500；换一台机器要先跑生产版的 `ip link show` 与 `tracepath`，再改这个常量。
- 第五组“无 ICMP + TCP 成功”打的是两个不同目标，只演示命令形状，不构成“同一目标禁 ICMP”的证明；正文已明确标注这个边界。
- 本例没有制造“中间路由器回类型 3 代码 4”的现场，因为该机器出口 MTU 正好等于路径 MTU；正文给出的是内核本机报错，另一条路径写的是判读方法。

## 可退

`run.sh` 只发包、只读状态，不改 MTU、不加防火墙规则、不装软件，因此不需要回滚。所有自建文件都在 `/root/luban817-verify-20261215/`；远程既有内容（容器、镜像、文件、目录、数据）一律未删。若读者自己在排查时临时加过 ICMP 放行规则，撤掉自己加的那条即可回到原状。
