# 7.17 容器设计模式：Sidecar 与 Init Container

对应：[7.17 容器设计模式：Sidecar 与 Init Container](../../../v2/L0-运行时底座/7-容器编排/7.17-容器设计模式.md)

两层演示回答两个不同的问题。`principle/main.go` 用纯 Go 模拟 Pod 内两类容器的启动语义（Init 按序且失败即闸门关闭、普通容器并行、共享卷传递文件），不依赖 K8s，`go run` 就能跑，回答「它怎么动」。`production/step.sh` 在真实 kind 集群里跑四种设计模式与两条失败路径，回答「上线后 YAML 长什么样、错在哪、怎么退」。

环境：远程 Ubuntu 24.04.1（内核 6.8.0-48-generic），Docker 29.10.2，kind 集群 `d78`（控制面容器 `d78-control-plane`，K8s v1.31.0，节点镜像 `kindest/node:v1.31.0`，两个节点已缓存 `busybox:1.36` 与 `nginx:alpine`）。远程可用内存约 460 MB，`go run` 编译会被 OOM killer（exit 137）杀掉，所以原理版采用「本地交叉编译 amd64 静态二进制 → 远程 Docker busybox 直接运行」的办法，两端跑的是同一份源码、逐字一致。

## 跑法

```bash
# 1 原理版：本地 go run（macOS，go1.27）或交叉编译后在远程 Docker 跑二进制
cd principle
go run main.go                                   # 本机
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o main.bin main.go
scp main.bin root@<远程机>:/root/luban717-verify-20261215/principle/main.bin
ssh root@<远程机> 'docker run --rm -e GOMAXPROCS=1 \
  -v /root/luban717-verify-20261215/principle:/src -w /src \
  busybox:1.36 /src/main.bin'

# 2 生产版：复用远程已有 kind 集群 d78，分段执行（每段独立 ssh，避免整脚本超时）
scp production/step.sh root@<远程机>:/root/luban717-verify-20261215/production/step.sh
for s in env init initfail sidecar ambassador adapter cleanup; do
  ssh root@<远程机> "bash /root/luban717-verify-20261215/production/step.sh $s"
done
```

`step.sh` 的 `env` 段先删再建 `luban717` 命名空间，其余段只改自己在这个命名空间里的对象；`cleanup` 段删掉 `luban717`。全程不碰远程既有容器、镜像或其它命名空间（历史实验的 `d78`、`luban714`、`luban716` 等原样保留）。`verify.sh` 是一次性跑完整套的旧版，保留供参考；远程内存紧张时逐段跑 `step.sh`。

## 真实输出

- [raw/principle-local.txt](raw/principle-local.txt) / [raw/principle-remote.txt](raw/principle-remote.txt)：三笔确定性账，双端 sha1 同为 `20f297beb21fff9e1f8e3a2da711e2f693de60d5`。账 1：fetch-war 写卷成功、check-config 缺配置失败 → 闸门关、main 未启动；账 2：补齐配置后两个 init 全 exit 0 → main 从卷读到 `WAR-BYTES`；账 3：app 与 shipper 读写同一个键，内容逐字一致。
- [raw/production-remote.txt](raw/production-remote.txt)：K8s v1.31.0 全套真实回显（sha1 `bfb5328412debc21cefd8e8d28ba63ee9a35f417`）。关键点：
  - Init 成功路径：两个 init 都 `Completed`，`FETCHED → CHECK_OK → Tomcat reads: WAR-BYTES`，共享卷把 WAR 从 init 传给主容器。
  - 失败路径：第二个 init `Error`、`exitCode=1`、stderr `CONFIG MISSING`，主容器停在 `PodInitializing`，`kubectl logs -c tomcat` 被拒（从未启动）。
  - Sidecar：app 写三行到 `emptyDir`，shipper 从同一卷读到 `log-line-1/2/3`，逐字一致。
  - Ambassador：backend Pod IP `10.244.119.54`、Service ClusterIP `10.96.123.97:80`；app 只连 `127.0.0.1:8080`，sidecar 用 `nc -lk -p 8080 -e /tmp/fwd.sh` 转发，拿到后端真实 HTML `<!DOCTYPE html>`；两容器同 Pod、同一 Pod IP `10.244.119.56`（共享 netns）。
  - Adapter：app 写私有格式 `jobs=7`，sidecar 转成 `# TYPE jobs gauge` / `jobs_total 7`。
  - 可退：删 `luban717` 后 `luban717 GONE (confirmed after 8s)`，`default`/`kube-system` 仍在。

## 可退命令（本次 cleanup 段已执行，仅删自建 namespace）

```bash
docker exec -i d78-control-plane kubectl delete ns luban717
```

## 浮动说明与验证边界

- Pod IP、Service ClusterIP、等待秒数、Pod UID 每次运行会变；判据是 `exitCode`、`reason`、日志文本与转发方向，不是具体 IP。
- Ambassador 转发用 busybox `nc -lk -e` 实现，说明「应用只连 localhost、代理决定后端」的出站语义；真实服务网格用 Envoy + iptables 劫持，配置与治理能力远超 nc，见正文对 30.5 的引用。本节不冒充 Envoy 的完整行为。
- Adapter 用 busybox `sed` 把 `jobs=7` 转成两行指标，说明「不动应用、在 sidecar 里标准化输出」的入站语义；真实 Adapter 要处理完整指标协议与并发，正文已写边界。
- 原理版账 3 用串行调用保证输出确定；真实 K8s 里 app 与 sidecar 并行、谁先谁后不保证——正文与原理版注释都点明了这一点，没有把串行演示当成 Kubernetes 的实际时序。
- 远程 OOM 导致不能在远端 `go run` 编译，改用本地交叉编译 + 远程跑二进制；这是环境限制，不是验证缺口，双端逐字一致已足够证明原理版可复现。
- **没有删除远程任何既有内容。** 本次新建并已清理：`luban717` 命名空间及其内全部 Pod/Service；保留远程 `/root/luban717-verify-20261215/` 目录（含 main.go、main.bin、step.sh、verify.sh、raw/），需要清理时按上面命令执行。
