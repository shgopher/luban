# 7.6 自愈、滚动更新与回滚 · 示例区

对应正文：[7.6 自愈、滚动更新与回滚](../../v2/L0-运行时底座/7-容器编排/7.6-自愈-滚动更新与回滚.md)

## 原理版（不依赖 Kubernetes）

```bash
cd principle
go vet main.go
go run main.go | tee raw-local.txt
```

用整数把三笔账算清：`maxSurge` 向上取整、`maxUnavailable` 向下取整；坏镜像时新 RS 1 个 0 Ready、旧 RS 3 个 3 Ready；revision 从 1 到 6 的走向与生产版一致。本机 Go 1.27.1/darwin 与远程 Ubuntu 24.04.1 + Go 1.24.5/linux 输出逐字一致，sha1 `3a59ee80c40b0d98d9f885f2bc3901dc2b0129f6`。

## 生产版（远程 kind 真集群）

环境：Ubuntu 24.04.1 LTS / kernel 6.8.0-48-generic / Docker 29.10.2 / kind v0.26.0 / `kindest/node:v1.31.0` / kubectl v1.31.0，单节点 1 CPU。

```bash
# 只在自建目录安装 kind/kubectl，不碰系统已有文件
bash production/setup-remote.sh
# 建集群（只建一次；已存在则跳过）
export PATH=/root/luban76-verify-20261215/bin:$PATH
kind create cluster --name d76 --image kindest/node:v1.31.0 --wait 240s
# 跑全部场景，输出落盘
bash production/run.sh > raw/production-remote.txt 2>&1
# 只删本脚本自建的集群
kind delete cluster --name d76
```

`production/run.sh` 自建 namespace `l76`、Deployment `web`、Service 与 PDB、两个本地镜像 `web:1.4.2` / `web:1.5.0`，覆盖六笔账：删 Pod 自愈、liveness 触发重启、readiness 摘 Endpoint、滚动时 UP-TO-DATE 与 AVAILABLE 的差、坏镜像停在中间态并报 `ProgressDeadlineExceeded`、回滚与 pause/resume。最后每 0.2 秒请求 Service 共 90 次，全部 HTTP 200。脚本只删自建 namespace 与镜像，不碰远程既有对象。

注意：

- `curl` 必须带 `--noproxy '*'`，否则会被环境代理截走，表现为莫名的 404。
- 端口转发先做一次 precheck 拿到 200 再计数；直接计数会把「端口不通」误读成发布结果。
- `progressDeadlineSeconds` 在清单里压成 30 秒，只为验证时不等默认 600 秒；正文明确标了这一点。
- 镜像是 `scratch` 空镜像，没有 shell；`preStop` 用同一个二进制的 `sleep` 子命令实现。

## 原始回显

- `principle/raw-local.txt`：本机原理版输出。
- `raw/production-remote.txt`：远程完整回显，212 行，sha1 `1a452b9840aead2293757cf6e10d285839bfc059`。

正文只摘关键行，完整上下文以这两份 raw 为准；Pod 名、IP、事件时间会随运行漂移，判据以事件文本与数值关系为准。
