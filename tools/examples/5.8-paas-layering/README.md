# 5.8 PaaS 平台的分层与本质 · 可复现证据

对应节：[5.8 PaaS 平台的分层与本质](../../../v2/L0-运行时底座/5-云计算基础/5.8-PaaS平台的分层与本质.md)

## 跑法

前置：Go 1.21+（原理版）；Docker（生产版）。远程优先，远程 Docker 守护进程不可用时退本地 Docker。

```bash
# 原理版：纯标准库，固定输入，任何环境逐字一致
cd tools/examples/5.8-paas-layering/principle
go run main.go

# 生产版控制器（在宿主运行，通过 docker CLI 观察/拉回副本数）
cd tools/examples/5.8-paas-layering/prod
go build -o controller-local main.go
PREFIX=luban58-local-app- DESIRED=2 ./controller-local observe
PREFIX=luban58-local-app- DESIRED=2 ./controller-local reconcile

# 远程全流程（远程 Ubuntu + Docker；被高负载挡住时可用本地兜底脚本）
ssh root@<host> 'bash -s' < tools/examples/5.8-paas-layering/run-remote.sh
bash tools/examples/5.8-paas-layering/run-local.sh
```

## 这个例子算什么 / 验什么

- **原理版（principle/main.go）**：把 PaaS 四层压成一条可手算的链——流量接入收到事件，生命周期管理定目标状态与副本数，控制器一次只补一个副本，能力层给出实际数。输入两次事件：`traffic_up`（1→3）与 `instance_down`（3→2→3），输出 10 行固定文本。
- **生产版（prod/main.go）**：真起 nginx 流量接入（`/`、`/app1/`、`/app2/`）与两个能力层容器；`docker stop` 制造漂移；控制器观察到 `observed=1 desired=2` 后 `docker start` 把副本拉回 2；再观察 `desired=3` 时缺口仍在，验证「没有控制器，监控看到也没人补」。

## 真实输出（raw/）

| 文件 | 环境 | 关键结论 |
|---|---|---|
| `local-go1.27.txt` | 本机 Go 1.27.1 / darwin | 两事件拟合：1→2→3，漂移 3→2→3，最终 `result converged` |
| `remote-go1.24.txt` | 远程 Ubuntu 24.04.1 / Go 1.24.5 | 往上逐字一致 |
| `remote-docker-principle.txt` | 远程 Docker 29.10.2 / alpine:3.20 | 静态二进制挂进容器，输出逐字一致 |
| `remote-docker-prod.txt` | 远程 Ubuntu / Docker 29.10.2 | **未跑通**：第二次执行时 load 70+，`docker ps` 12 秒超时；首跑暴露真实坑——先起边缘会在 nginx 启动期报 `host not found in upstream`，必须先起能力层 |
| `local-docker-prod.txt` | 本机 Docker 29.9.2 / nginx:alpine | 全流程真回显：`edge=ok` / `app=1` / `app=2`；漂移后 `observed=1`、`curl: (28) Operation timed out`、`http_code=000`；控制器 `step=1 action=start` 后 `observed=2 ... result=converged`；边缘停掉后 `curl_exit=7`；`desired=3` 时 `observed=2` 缺口仍在 |

## 浮动说明

- 能力层容器被停后，边缘到 `/app2/` 的表现取决于 DNS 缓存与网络实现：本地 Docker Desktop 上是 5 秒连接超时（`http_code=000`），不是固定 502；正文按真实回显写，不承诺具体状态码。
- 远程宿主 load 70+、1 核 2G，`docker ps` 都超时，生产版按用户授权退到本地 Docker；远程只完成原理版三端一致与环境/网络准备，不编造生产回显。
- 示例里的 nginx 容器只用来演「流量接入」这一层，不等于真实 CDN / 网关；生产版验证的是分层与闭环是否可跑通，不是任何厂商 PaaS 的承诺。

## 清理

本地自建的三个容器、网络与 `/tmp/luban58-local` 已在取完回显后清理，回查残留为 0；`prod/controller-local` 二进制也已删除，需要复跑时按上面的命令重新 `go build`。远程那一半（`/root/luban58-20261216/`、`luban58-edge`、`luban58-app-1/2`、`luban58-net`）保留，未删除任何远程既有对象，需要清理时先确认没有别的任务在用，再执行下面命令。

```bash
# 本地：只删本次自建对象
docker stop luban58-local-edge luban58-local-app-1 luban58-local-app-2 2>/dev/null
docker rm luban58-local-edge luban58-local-app-1 luban58-local-app-2 2>/dev/null
docker network rm luban58-local-net 2>/dev/null
rm -rf /tmp/luban58-local

# 远程：只删本次自建对象（执行前请确认没有别的任务在用）
ssh root@<host> 'docker stop luban58-edge luban58-app-1 luban58-app-2 2>/dev/null; \
  docker rm luban58-edge luban58-app-1 luban58-app-2 2>/dev/null; \
  docker network rm luban58-net 2>/dev/null; rm -rf /root/luban58-20261216'
```
