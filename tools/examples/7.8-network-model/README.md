# 7.8 网络模型 · 两层演示

对应正文：[7.8 网络模型](../../../../v2/L0-运行时底座/7-容器编排/7.8-网络模型.md)

## 原理版：Go 走四笔账

跑法：

```bash
cd principle
go run .
go vet ./...
```

真实输出（本机 Go 1.27.1/darwin 与远程 Ubuntu 24.04.1/Go 1.24.5/linux 逐字一致，sha1 `9e98b465a96215dbebdf00e28b45976222312683`，保存在 `raw/principle.txt`）：

```text
账1 CNI ADD: flannel → bridge+host-local, ifname=eth0, ip=10.244.1.7/24, mtu=1410
账1 CNI DEL: ok（同一份 delegate 记录用于回收）
账2 VXLAN: vni=1 udp=4789 outer=172.18.0.2->172.18.0.3 overhead=50B mtu=1500-50=1450(cfg=1410)
账3 SCOPE: podSelector 只选策略所在命名空间的 Pod
账3 OR:  allow=2 [prod/probe prod/api]
账3 AND: allow=1 [prod/api]
账4 DNS: api.example.com dots=2 ndots=5 → 6 次查询; ndots=2 → 1 次查询
```

四笔账分别对应正文的 CNI 调用约定、VXLAN 封装开销、`from/to` 的 OR/AND 与命名空间作用域、DNS `ndots`。程序不连集群，去掉 K8s 也能独立跑。

## 生产版：远程 Ubuntu + Docker + kind + Calico(VXLAN)

环境：Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / Docker 29.10.2 / kind v0.26.0 / `kindest/node:v1.31.0` / kubectl v1.31.0 / Calico v3.29.0（VXLAN 后端，IPIP=Never）。远程自建目录 `/root/luban78-verify-20261215/`，kind / kubectl 与脚本都放在该目录，不写系统配置。

跑法（远程，先由外部脚本建好双节点集群 `d78` 并安装 Calico）：

```bash
L78_ROOT=/root/luban78-verify-20261215 ./run.sh
```

脚本只创建/删除自建命名空间 `l78-prod`、`l78-dev` 及其中的 Pod/NetworkPolicy；结束删除这两个命名空间，不碰 kind 集群和其他对象。完整真实回显在 `raw/remote-production.txt`（sha1 `be26e7b0858f085a70d31a3863010fd08acbf965`）。关键判据：

```text
ENV k8s=v1.31.0 calico=v3.29.0 docker=29.10.2
PODS web=10.244.119.5 node=d78-worker; clients on d78-control-plane
DP-2 vxlan id 4096 ... dstport 4789
DP-3 66:b3:76:10:d5:46 dst 172.18.0.2 self permanent
ROUTE-CP 10.244.119.0/26 via 10.244.119.0 dev vxlan.calico onlink
T1 BASE: 三个客户端 rc=0
T2 INGRESS DENY: 三个客户端 rc=1（wget: download timed out）
T3 ALLOW podSelector app=probe: prod/probe rc=0，其余 rc=1
T4 OR: prod/probe rc=0，prod/api rc=0，dev/api rc=1
T5 AND: prod/probe rc=1，prod/api rc=0，dev/api rc=1
T6 DNS baseline rc=0 → egress-denied rc=1 → 放行 kube-system:53 后 rc=0
ROLLBACK: 两个命名空间及其策略删除，kind 集群 d78 未动
FW/CHAIN: :cali-from-wl-dispatch - [0:0]；-A cali-fw-cali2861d51de20 ... -j cali-pro-kns.kube-system
KUBE_NWPLCY_COUNT=0（v1.31 + Calico v3.29 集群里旧 kube-proxy 策略链不存在）
```

三条失败路径分别是「默认拒绝入站后三个客户端全超时」「只按 podSelector 放行时跨命名空间客户端仍不通」「默认拒绝出站后 DNS 超时」；每条都在同一份回显里给出修法后的复测。`rollback` 是删除两个测试命名空间，触发条件是实验结束或策略把自己锁死要重来。

浮动说明：Pod IP（`10.244.119.5/6`）、VTEP MAC、iptables 链后缀、`cali*` 接口名随每次创建变化，不复现逐字值；rc、状态、链名前缀、VXLAN VNI/UDP 端口这些判据稳定。Flannel 示例里的 `mtu=1410`、`VNI=1` 是配置示例，与本次 Calico 实测的 VNI 4096 不是同一套集群，正文已明写。
