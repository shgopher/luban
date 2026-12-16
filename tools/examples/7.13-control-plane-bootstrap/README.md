# 7.13 集群搭建与控制面自举

对应：[7.13 集群搭建与控制面自举](../../../v2/L0-运行时底座/7-容器编排/7.13-集群搭建与控制面自举.md)

本目录给出两层演示：`main.go` 是不依赖集群的原理版，模拟 kubelet 扫描 manifests 目录并生成 Static Pod；`production/verify.sh` 是生产版，在已有 kind 节点容器里只读检查真实控制面。两层回答同一个问题：**apiserver 还不存在时，谁来把它启动起来？**

## 跑法

原理版（本机 Docker，容器跑完即删）：

```bash
cd tools/examples/7.13-control-plane-bootstrap
docker run --rm -v "$PWD/main.go":/src/main.go:ro -w /tmp golang:1.24-alpine \
  sh -c 'cp /src/main.go . && go vet main.go && go run main.go'
```

生产版（远程 Ubuntu 24.04.1 / Docker 29.10.2，复用既有 kind 节点容器，只读）：

```bash
NODE=d78-control-plane sh production/verify.sh
```

若读者要自己建一个可丢弃的集群，命令形态如下；本次**未执行**，因为远程已有 `d78` 集群，且不改动既有内容：

```bash
kind create cluster --name luban713 --image kindest/node:v1.31.0 --wait 0s
NODE=luban713-control-plane sh production/verify.sh
kind delete cluster --name luban713   # 仅删除你自建的同名集群；本次未执行
```

## 真实输出

见 [raw.txt](raw.txt)。要点：

- 原理版输入 3 个 YAML 文件名，排序后输出 3 个带 `-d78-control-plane` 后缀的 Pod 名，与生产版静态 Pod 命名规则一致。
- 生产版 `kubeadm version -o short` 为 `v1.31.0`；`/etc/kubernetes/manifests` 下正好 4 份清单；四个控制面 Pod 名都以 `-d78-control-plane` 结尾。
- apiserver 清单实测字段：`hostNetwork: true`、`priorityClassName: system-node-critical`、`cpu: 250m`、`--authorization-mode=Node,RBAC`。注意 kind 把 Service 网段写成 `10.96.0.0/16`，而 kubeadm 上游默认值是 `10.96.0.0/12`，两者不能混说。
- 两条失败路径：错误路径 `/etc/kubernetes/kube-apiserver.yaml` 报 `No such file or directory`；指错 kubeconfig 时 `kubectl get nodes` 报 `connection refused`。
- `kubeadm config print init-defaults` 实测默认值：`kubernetesVersion: 1.31.0`、`dnsDomain: cluster.local`、`serviceSubnet: 10.96.0.0/12`。
- `kubeadm certs check-expiration` 实测 apiserver 证书剩余 364 天。

## 浮动说明

- 原理版输出固定；改 `names` 切片后 Pod 数和名字会变。
- `AGE`、`EXPIRES`、`TTL` 随运行时间变化；`raw.txt` 保留的是 2026-12-15 当次回显。
- `priorityClassName` 在 kind v1.31.0 里实测为 `system-node-critical`；其他 kubeadm 版本或发行版可能不同，改配置前先看自己机器上的清单。
- 本次未复现「未装 CNI 导致 NotReady」：既有集群已装 Calico。复现条件是新建集群并跳过 CNI 安装；这一步会改动集群，本次没做。
