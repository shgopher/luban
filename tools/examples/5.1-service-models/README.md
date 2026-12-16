# 5.1 服务模型：可运行账与远程责任边界证据

对应正文：[5.1 服务模型：IaaS / PaaS / FaaS](../../v2/L0-运行时底座/5-云计算基础/5.1-服务模型.md)。

## 原理版：`principle/main.go`

一份固定参数的成本模型：峰均比 10× / 2× / 1.1× × 平均并发 10 / 100 / 1000，两种负载画像（IO 型 0.05 vCPU / 0.25 GiB，CPU 型 1 vCPU / 1.7 GiB），另算打包率（8 vs 1）与「100 并发每天 2 小时」的闲置账。不联网、不需要云账号。

```bash
cd principle
go vet main.go && go run main.go
```

三端输出逐字一致，12 行数据的 sha1 都是 `94fbf913d9a87fb755032af07ae50ba849ba9941`：

| 环境 | 版本 | 回显 |
|---|---|---|
| 本机 macOS | Go 1.27.1/darwin | `raw/local-principle-go1.27.txt` |
| 远程 Ubuntu 原生 | Go 1.24.5/linux | `raw/principle-remote.txt` 第一块 |
| 远程 Docker | `golang:1.24-alpine` | `raw/principle-remote.txt` 第二块 |

单价是**比较用的设定**（$0.0000167/GB-秒 + $0.20/百万次；实例 $31/月 = 1 vCPU / 2 GiB，一月按 730 小时），不是云厂商报价；换单价只改常量。`≥` 表示大于或等于，例如峰均比 ≥ 5 就是 5 倍及以上。

正文表格修正了原稿两格错数：峰均比 1.1×、平均并发 1000 时 IO 型应为 $4,309、CPU 型应为 $34,472；原稿写成 2× 那行的 $7,750 / $62,000。

## 生产版：远程 Ubuntu + Docker 复现三层责任线

环境钉死：Ubuntu 24.04.1、内核 6.8.0-48-generic、Docker Engine 29.10.2、基础镜像 `alpine:3.20`（摘要 `sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc`）、Go 1.24.5 静态二进制。远程主机 1 vCPU / 1968 MiB，同时有别的实验在跑。

上传与跑法（`H` 换成远程自建目录）：

```bash
ssh root@<host> 'mkdir -p $H/principle $H/production/app $H/production/fn'
scp principle/main.go root@<host>:$H/principle/
scp production/app/{main.go,Dockerfile} root@<host>:$H/production/app/
scp production/fn/{main.go,Dockerfile} root@<host>:$H/production/fn/
ssh root@<host> "cd $H && CGO_ENABLED=0 /usr/local/go/bin/go build -o production/app/app ./production/app/main.go && CGO_ENABLED=0 /usr/local/go/bin/go build -o production/fn/fn ./production/fn/main.go"
ssh root@<host> "bash $H/run-remote-paas.sh"   # raw/production-paas.txt
ssh root@<host> "bash $H/run-remote-faas.sh"   # raw/production-faas.txt
```

`run-remote-stage1.sh` / `run-remote-stage2.sh` 是过程脚本：stage1 的 `docker build` 与 stage2 的首次端口冲突尝试在远程负载下被中断，原始回显保留为 `raw/stage1-interrupted-build.txt`、`raw/stage1-early-attempt.txt`（真实失败，不删改）；最终证据取自两段独立脚本。

### 实际拿到的证据

- **IaaS**：`hostname=decn2JoL49VcE`、`uname -r=6.8.0-48-generic`、`nproc=1`、`vm.swappiness=60`、`systemctl is-active ssh=active`——SSH 进去就能读内核与参数，这些权限归你。
- **PaaS**：带 healthcheck 与 `--restart=unless-stopped` 的容器先 `healthy`；请求 `/crash` 让进程自己 `exit 1`，`docker inspect` 得 `health=healthy restarts=1 running=true`，再请求 `/` 回到 `app=ok`。扩容执行第二次 `docker run` 后实例数 2。失败路径：`Bind for 127.0.0.1:19081 failed: port is already allocated`（外层 25 秒超时 rc=124）。可退：`docker rm -f luban51-paas luban51-paas2`，自建实例数 0。
- **FaaS**：两次冷调用各写 `/tmp/marker`，第二次仍 `state_seen=no`；复用热进程连调两次，第二次 `state_seen=yes`；`EVENT=slow` + `timeout 2` 得 `rc=124 elapsed_ms=2085`；调用结束自建函数容器数 0。

### 浮动说明与验证边界

- 冷调用往返 22473ms / 16894ms、热进程 4278ms / 2590ms 是远程机器负载下的容器创建 / exec 往返，**不是云 FaaS 冷启动指标**，只能说明「新建实例比复用慢」。
- 云厂商的单次时长上限（公开口径常见 15 分钟）、并发配额、触发器/IAM/VPC 绑定、真实账单与冷启动指标：未验证，缺云账号、平台指标接口与对应触发器配置。
- 端口冲突那条命令外层用了 `timeout 25`，回显中的 `rc=124` 是超时包装的退出码；报错文本来自 Docker daemon，不是业务进程。
- 脚本只创建 `/root/luban51-verify-20261216/` 与 `luban51-*` 自建容器，跑完 `--rm` 或 `rm -f`；未删除远程任何既有容器、镜像、目录或数据。两个中断脚本里由我们的命令遗留的孤儿容器已按名字/ID单独清理，其他章节的自建对象一概未碰。
