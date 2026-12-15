# 8.8 NAT 与端口映射 — 可复现示例

对应节：[8.8 NAT 与端口映射](../../../v2/L0-运行时底座/8-网络/8.8-NAT与端口映射.md)

两层演示：原理版是可手算的 NAT 映射表与端口账，生产版是远程 Ubuntu 上真的 netns + iptables SNAT / DNAT / PAT。本机 Go 1.27.1（macOS）与远程 Go 1.24.5（Ubuntu 24.04.1）原理版输出逐字一致。

## 原理版：四笔账

```bash
cd principle && go run main.go
```

输出见 `principle/local-principle.txt` 与 `principle/remote-principle.txt`，两端 sha1 均为 `439b7c78b3a3ff885a93ed8b63ae95aa7adbfc97`。四笔账：

1. SNAT 出站查表与回包反查；
2. DNAT 只改目的，源 IP 不变；
3. 端口段 40000–40009 共 10 个，12 条连接失败 2 条；整段 1024–65535 共 64512 个端口；
4. XFF 取第一段可伪造，取最后一跳才可信。

不联网、不取时间、不用随机数。

## 生产版：真实 Linux NAT

```bash
# 远程 Ubuntu（需要 root 与 netns 能力）
cd /root/luban88-verify-20261214/production
RUN=$PWD bash run.sh
```

脚本只创建 `luban88in` / `luban88rt` / `luban88out` 三个命名空间与其中的规则，退出只停自己起的进程；不删任何既有对象。本机 macOS 没有 Linux netns/iptables，生产版只在远程验证。

真实回显见 `production/remote-production.txt`（sha1 `5209a4f10f64e51dd7eb992d517334e986161a6b`），服务端原始日志见 `remote-in-server.log` / `remote-out-server.log`：

| 场景 | 关键回显 |
|---|---|
| A 有 MASQUERADE | `remote=198.51.100.1:48534`（源 IP 被改成 NAT 地址） |
| B 撤掉 MASQUERADE | `curl: (28) Connection timed out`，服务端日志停在撤规则前的 3 行 |
| C DNAT | 内侧服务端看到 `remote=198.51.100.2:45596`（源 IP 保留） |
| D 撤掉 DNAT | `curl: (7) Failed to connect to 198.51.100.1 port 19088` |
| E 同本地端口 PAT | `10.88.0.2:19090 → .1:19090`，`10.88.0.3:19090 → .1:63244` |
| F 规则计数器 | MASQUERADE `3 pkts`，DNAT `1 pkts` |
| G XFF | NAT 后后端仍看到 `xff=1.2.3.4`，NAT 不改应用层头 |

## 文件说明

- `principle/main.go` — 原理版四笔账
- `production/who.go` — 打印服务端所见源 IP 与 XFF 的真实 HTTP 后端
- `production/pat.go` — 两个内网地址用同一源端口连同一外部端点
- `production/run.sh` — 建网、改规则、七场景、回滚与退出的完整脚本
- `production/remote-production.txt` — 远程原样回显

## 浮动说明

- NAT 分配的外部端口（如 `63244`）与 iptables 计数器是累计值，重跑会变；正文只把「同一个公网 IP 的不同外部端口」「计数器非零」当可复跑结论，不逐字对拍。
- 本机不跑生产版：macOS 没有 `ip netns` 与 Linux iptables，远程 Ubuntu 是唯一生产验证环境。
- `/proc/net/nf_conntrack` 在这台 Ubuntu 的内核/netns 下不存在，改以 iptables 计数器证明 NAT 规则确实处理过包。
