# 6.7 容器存储与网络 · 示例区

对应节：[6.7 容器存储与网络](../../v2/L0-运行时底座/6-容器技术/6.7-容器存储与网络.md)

本目录把正文里所有实测数字的原始回显和源码收在一起，每条都能照命令复跑。

## 目录结构

- `principle/main.go` —— 原理版：纯 Go 标准库，模拟「可写层 vs 卷」的生命周期与「Service 名字解析」，不依赖 Docker。
- `raw/principle-local.txt` —— 原理版本机回显（macOS，本地 Go）。
- `raw/principle-remote.txt` —— 原理版远程 Ubuntu Go 1.24.5 回显，与本机逐字一致（sha1 同为 `660419c4…`）。
- `raw/local-storage.txt` / `raw/local-storage2.txt` —— 本地 Docker 29.9.2 存储侧：命名卷存活、bind mount 同一份数据、commit 不带卷、`docker system df`。
- `raw/local-network.txt` —— 本地 Docker 29.9.2 网络侧：bridge IPAM、容器 eth0/DNS、按容器名解析、端口映射 curl。
- `raw/remote-network.txt` —— 远程 Ubuntu 24.04.1 / Docker 29.10.2 网络侧轻量验证：bridge IPAM 与 MTU=1500（交叉证据）。
- `raw/remote-storage.txt` —— 远程存储侧未完成部分（服务器负载 50+ 被中断，保留以说明为何存储证据以本地为准）。

## 跑法

前置：本机装 Go（任意 1.20+）与 Docker；远程验证需一台装 Go/Docker 的 Linux，且能用 SSH 公钥登录。

原理版（两端各跑一次，输出应逐字一致）：

```bash
cd principle && go run main.go            # 本机
# 远程：scp main.go root@<host>:/tmp/l67p.go && ssh root@<host> 'go run /tmp/l67p.go'
```

存储侧（本地，用共享的 `/tmp` 做 bind mount）：

```bash
docker volume create luban67-data
docker run -d --name l67-v1 -v luban67-data:/data alpine:3.20 \
  sh -c 'echo "卷里的数据-persist" > /data/persist.txt; echo "可写层数据-ephemeral" > /tmp/ephemeral.txt; sleep 120'
docker rm -f l67-v1
docker run --rm -v luban67-data:/data alpine:3.20 cat /data/persist.txt   # 还在
mkdir -p /tmp/luban67-hostdir && echo "宿主原始内容" > /tmp/luban67-hostdir/shared.txt
docker run -d --name l67-bind -v /tmp/luban67-hostdir:/data alpine:3.20 sleep 120
docker exec l67-bind sh -c 'echo "容器写入的一行" >> /data/shared.txt'
cat /tmp/luban67-hostdir/shared.txt       # 宿主看到容器写的一行
```

网络侧（本地，按容器名解析）：

```bash
docker network create l67-net
docker run -d --name l67-web --network l67-net -p 18099:80 alpine:3.20 \
  sh -c 'while true; do echo -e "HTTP/1.1 200 OK\r\nContent-Length: 13\r\n\r\nl67-web-ok!" | nc -l -p 80; done'
docker run -d --name l67-cli --network l67-net alpine:3.20 sleep 120
docker exec l67-cli ping -c 1 l67-web     # 解析到容器 IP，不记 IP
curl --noproxy '*' http://127.0.0.1:18099/
docker network inspect bridge -f '{{json .IPAM.Config}}'
```

远程 MTU 交叉验证（纯查询，不需要创建容器）：

```bash
ssh root@<host> 'docker network inspect bridge -f "{{json .Options}}"'
```

## 可退（清理自建资源）

```bash
docker rm -f l67-v1 l67-bind l67-web l67-cli 2>/dev/null
docker volume rm luban67-data 2>/dev/null
docker network rm l67-net 2>/dev/null
docker rmi l67-snapshot:20261216 2>/dev/null
```

本机与远程都已执行过清理，未残留任何自建容器、卷或网络；远程既有的数据库容器与网络未改动。

## 浮动说明

- 容器 IP（`172.17.0.2`、`172.19.0.2`）、`ping` 时延、`macOS` 的 inode 号每次会变，正文只把它们当「名称解析到某个 IP」的证据，不当固定值。
- MTU 是环境特性：Docker Desktop 走虚拟机环路是 `65535`，远程真 Linux 是 `1500`；生产以物理网卡和 CNI 配置为准。
- 原理版输出固定，两端 sha1 一致；若 Go map 打印顺序不同，注意 map 只有一项时顺序稳定。
