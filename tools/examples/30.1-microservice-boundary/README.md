# 30.1 微服务的定义与前提：可复跑示例

对应正文：[30.1 微服务的定义与前提](../../../v2/L2-架构风格/30-微服务/30.1-微服务的定义与前提.md)。

这份示例回答两个问题：

1. 一次进程内函数调用和一次本机 HTTP 调用，差多少？（原理版 `-mode bench`）
2. 把两个模块真的拆成两个进程后，成功、拒连、超时分别长什么样？（生产版 `-mode server` / `-mode client`）

## 跑法

本机（macOS / Linux 均可，需 Go 1.21+）：

```bash
cd tools/examples/30.1-microservice-boundary
go run main.go -mode bench
go run main.go -mode inproc
```

同一份代码交叉编译到远程 Linux（本机 Go 1.27.1，`CGO_ENABLED=0`）：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/lab301-linux main.go
scp -o BatchMode=yes /tmp/lab301-linux root@189.24.91.75:/tmp/luban301-lab/lab301
```

远程一次会话里跑完生产版三条路径（服务端只监听回环，结束只结束自己启动的那个进程）：

```bash
ssh -o BatchMode=yes root@189.24.91.75 '
cd /tmp/luban301-lab
./lab301 -mode bench
./lab301 -mode inproc
./lab301 -mode client -target http://127.0.0.1:38082/pay -timeout 500
(./lab301 -mode server -port 38081 > server.log 2>&1 & srv=$!; sleep 1
 ./lab301 -mode client -target http://127.0.0.1:38081/pay -timeout 1000
 ./lab301 -mode client -target "http://127.0.0.1:38081/pay?delay=800" -timeout 200
 kill $srv 2>/dev/null || true)'
```

## 真实输出

- `raw-local.txt`：本机 macOS / Apple M1 / Go 1.27.1 的 `-mode bench` 回显。
- `raw-linux.txt`：远程 Ubuntu 24.04.1 / Go 1.24.5 / linux-amd64 的 bench、inproc、拒连、成功、超时五段回显。

数字会漂：进程内每次 0.7–1.5 ns、loopback p50 几十微秒是量级结论，不是固定值；倍数是两次实测相除， 机器负载不同会差几倍。**不要拿正文里的倍数当 SLA**。

## 边界

- bench 只测本机 loopback，不含跨机网络、序列化与注册发现；跨机还要再加一个网络往返。
- 生产版的两个进程在同一台机器上、都用回环地址；它演示的是「独立进程 + 网络边界 + 失败路径」，不是真实机房拓扑。
- 远程只在 `/tmp/luban301-lab` 新建文件、启动并结束自己那一个服务端进程；没有删除远程任何容器、镜像、文件或数据。
