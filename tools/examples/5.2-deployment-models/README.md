# 5.2 部署模型：公有 / 私有 / 混合 · 示例区

对应节：[5.2 部署模型](../../../v2/L0-运行时底座/5-云计算基础/5.2-部署模型.md)

## 原理版（`main.go`）

不需要云账号、不需要 Docker：把机房电价、折旧、人力摊成一笔可复算的账，回答「利用率掉下来时，自建单价为什么反而变贵」。

```bash
cd tools/examples/5.2-deployment-models
go run main.go
```

真实回显：

| 文件 | 环境 | sha1（程序输出） |
|---|---|---|
| `raw/local-go1.27.txt` | 本机 go1.27.1 darwin/arm64 | `cf0b09a70f018e87788b75cf64e44c907739a722` |
| `raw/remote-go1.24-native.txt` | 远程 Ubuntu 24.04.1 / go1.24.5 linux/amd64 原生 | 同上 |
| `raw/remote-docker-go1.24.txt` | 远程 `alpine:3.20` 容器中跑 `CGO_ENABLED=0` 静态二进制 | 同上 |

三份逐字一致。固定成本 ¥3533.27/月、满负荷 ¥27.60/vCPU·月、盈亏平衡利用率 12.55% 都由这组显式假设算出；换掉 `main.go` 里的常量即可复算。假设不是任何云厂商的报价。

## 生产版（远程 Ubuntu + Docker 沙盘）

环境钉死：Ubuntu 24.04.1 LTS、内核 `6.8.0-48-generic`、Docker 29.10.2（overlayfs）、`nginx:alpine`（共享配置/制品服务）、`alpine:3.20`（业务容器）。远程 1 vCPU，跑实验时 `load average` 在 16–57 波动，时间类数字只在本环境成立。

脚本 `run-remote-v2.sh` 分三段跑，避免远程高负载下一次 SSH 超时：

```bash
# 远程自建目录 /root/luban52-20261216/，main.go 与脚本已上传
ssh root@<host> 'bash /root/luban52-20261216/run-remote-v2.sh 1'   # 建网 + 共享配置 + 两套环境启动
ssh root@<host> 'bash /root/luban52-20261216/run-remote-v2.sh 2'   # 两条失败路径 + 自助开通计时
ssh root@<host> 'bash /root/luban52-20261216/run-remote-v2.sh 3'   # 跨环境网络：先不通，再打通并量字节
```

| 原始回显 | 关键证据 |
|---|---|
| `raw/remote-docker-sandbox-stage1.txt` | L12 配置服务同时挂在两张网（`.2`/`.2`）；L13、L17–L18 两套环境都从同一个配置服务拿到 `app-config-v1` |
| `raw/remote-docker-sandbox-stage2.txt` | L4 `wget: can't connect to remote host (127.0.0.1): Connection refused`（地址写错）；L7 `wget: bad address 'luban52d-cfg'`（环境没接共用层）；L10 `docker_run_elapsed=51.78s`（远程高负载，不是云厂商开通时间） |
| `raw/remote-docker-sandbox-stage3.txt` | L6 `nc: ... Operation timed out`（没打通网络）；L9 `recv_bytes=16777216`（打通后收满 16 MiB）；L11 按假设单价换算 30 TB/月 = ¥19,200/月 |
| `raw/remote-docker-sandbox-attempt1.txt` | 真实排错过程：`alpine:3.20` 没有 `httpd` applet（`exec: "httpd": executable file not found in $PATH`），改用 `nginx:alpine` 后成功 |

**沙盘边界（务必连同结论一起读）**：

1. 两张 Docker bridge 网模拟的是「私有 / 公有」两种部署形态，不是任何厂商的真实专有云或公有云；容器名解析与 `nginx` 静态文件只用来演示「共用控制面」这一机制。
2. ¥0.64/GB 是算例参数（由 $0.09/GB × 7.1 换算），不是报价；正文把它写成假设，不写成事实。
3. 51.78 秒是这台 1 核高负载机器上的 `docker run`，不能拿来当云的开通 SLA；它只说明「能自助调用」与「瞬时可用」是两件事。
4. `recv_bytes=16777216` 是真实测到的接收字节；换成 1 TB/天的月流量是算例外推，不是本沙盘真传了 30 TB。

## 可退（需确认后执行）

本轮**没有删除远程任何既有内容**；仅自建了 `/root/luban52-20261216/`、`luban52*` 网络与 `luban52*`/`luban52b*`/`luban52c*`/`luban52d*` 容器（部分早期尝试为失败退出态）。确认不再需要时，按「先列清单、再删」执行：

```bash
docker ps -a --filter 'name=luban52' --format '{{.Names}} {{.Status}}'
docker network ls --filter 'name=luban52' --format '{{.Name}}'
# 核对清单后，仅删上面列出的自建对象：
docker rm -f <上面列出的自建容器名>
docker network rm luban52-priv luban52-pub luban52-isolated
# 目录 /root/luban52-20261216/ 确认无留存证据后再删
```

## 浮动说明

容器 ID、IP（如 `dst_ip=172.31.53.4`）、`load average`、开通耗时每次重跑都会变；正文只引用固定字节数、程序输出与错误类型，不把这些浮动值当结论。
