# 8.7 VPC、子网、安全组：示例区

对应节：[8.7 VPC、子网、安全组](../../../v2/L0-运行时底座/8-网络/8.7-VPC、子网、安全组.md)。

## 原理版（纯 Go，零依赖）

固定输入：`10.0.0.0/16`、`10.0.1.0/24`、`10.0.2.0/28` 三个网段，以及一对重叠网段 `192.168.0.0/16` 与 `192.168.10.0/24`。程序只用标准库 `net/netip` + `encoding/binary` 算地址总数、末地址、可用 IP（按 AWS 每子网保留 5 个）和重叠判断。

```bash
cd principle
go run main.go          # 真实回显见 raw.txt（本机 go1.27.1 darwin/arm64）
go vet main.go
```

远程回显见 `principle/raw-remote.txt`（Ubuntu 24.04.1，go1.24.5 linux/amd64；在 `/tmp` 下运行会多一行 `go: warning: ignoring go.mod in system temp root /tmp`，与本程序无关）。浮动说明：无随机数、无时间依赖，任何机器输出应逐字一致。

## 生产版（Ubuntu 24.04.1 + iproute2 6.1.0 + nftables 1.0.9）

`production/run.sh` 在一台 Ubuntu 24.04.1 上新建 4 个专属网络命名空间：`luban87c-r`（路由）、`luban87c-c`（客户端 10.87.1.0/24）、`luban87c-s`（服务 10.87.2.0/24）、`luban87c-s2`（服务 2 10.87.3.0/24），用 veth 互连并把路由器打开 `ip_forward`。随后依次演示：

1. 基线跨子网 `ping` 通；
2. 无状态 NACL 只放行入站 `echo-request`、出站默认丢 → 100% 丢包；
3. 追加出站 `echo-reply` 规则（补偿式回滚）→ 恢复；
4. 有状态安全组只写入站允许 + `ct state established` → 回包自动放行；
5. 客户端默认网关写错 → 100% 丢包，改回即恢复。

```bash
PREFIX=luban87c sh production/run.sh   # 真实回显见 production/raw-prod.txt
```

前置：Linux 内核开启网络命名空间、root 权限、`ip`/`nft`/`ping`。浮动说明：`ping` 的 `time=` 与 `mdev` 会随机器的负载和链路微微变化，正文只引用「0% / 100% packet loss」这个稳定判据；命名空间名和 IP 段（`10.87.x`）是示例专用，未与宿主现有网络重叠。

## 边界与不删除声明

- 脚本只创建命名空间、veth、地址与 nft 规则；**没有删除远程服务器上的任何已有容器、镜像、文件、目录、数据或规则**。重跑请换 `PREFIX`，不要在未确认前清理旧资源。
- 这里的 `nftables` 表只复现「有状态 / 无状态」规则语义，不是云厂商控制台的安全组/NACL 产品本身；云上对应配置步骤由正文文字给出，不在本示例区冒充真实云 API 回显。
- 原理版按 AWS 惯例每子网保留 5 个地址；其他云厂商的保留数可能不同，移植时以该云文档为准。
