# 55.7 优雅停机 · 可运行示例

对应节：[55.7 优雅停机：发布不丢请求的五个动作](../../v2/L5-工程效能/55-发布与回滚/55.7-优雅停机.md)

正文里的 Go 片段、命令和输出都是摘录；这里放完整源码、nginx 配置、远程验证脚本与原始回显。远程验证在 2026-12-17 完成，环境为 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic，1 核 2G）+ Docker 29.10.2 + `golang:1.24-alpine`（Go 1.24.13）+ `nginx:1.27-alpine` + `alpine:3.20`。

## 目录

- `principle/main.go`：原理版，真实 `net/http` + 真实 SIGTERM，把 D 缩成 250ms 看清 `[0, D)` 窗口
- `production/app/main.go`：生产版被发布服务（`:8080`，环境变量 `INSTANCE` / `GRACE_WAIT` / `DRAIN_TIMEOUT` / `NAIVE`）
- `production/loadgen/main.go`：压测客户端，每 50ms 发一个请求，按状态码和 `instance=` 统计
- `production/nginx-{old,new,bad}.conf`：三种 upstream 配置（旧实例 / 新实例 / 故意写错的 `oldx`）
- `production/run-remote.sh`：一键复现 A（优雅）/ B（立刻退出反例）/ C（SIGKILL 137）/ D（排空超时）/ E（坏配置回退）
- `raw/`：原始输出（`01` 原理版本机、`02` 原理版本地 Docker、`03` 原理版远程 Docker 静态二进制、`04` 原理版远程 Docker `go run`；生产版为 `00` 环境与 `01`–`05` 各场景）
- 二进制不入库：`production/bin/app`、`production/bin/loadgen`、`principle/bin-linux-amd64` 由下面命令临时构建并放到远程 `/root/luban557-20261217/`

## 原理版跑法

```bash
# 本机 Go 1.24+
go run principle/main.go

# 本地 Docker（Go 1.24.13）
docker run --rm -v "$PWD/principle:/w" -w /w golang:1.24-alpine \
  sh -c 'go vet main.go && go run main.go'

# 远程 Docker（Ubuntu + Docker 29.10.2）
docker run --rm -v "$PWD/principle:/w" -w /w golang:1.24-alpine \
  sh -c 'go version && go vet main.go && go run main.go'
```

输入固定：6 个请求 `t=0..250ms` 每 50ms 一个，每个处理 100ms，SIGTERM 在 `t=60ms`，`D=250ms`。预期输出（本机、本地 Docker、远程 Docker 逐字一致）：

```text
原理版：真实 net/http + SIGTERM（时间缩到毫秒）
输入：6 个请求 t=0..250ms 每 50ms 一个；每个处理 100ms；SIGTERM 在 t=60ms；D=250ms

模式           请求   成功   失败   失败构成
立即退出         6    0    6    EOF=2, connection refused=4
等摘除+排空       6    6    0    -

读法：立即退出时，[0,60ms) 内进来的 2 个在途请求被掐断（EOF），
之后 4 个连不上已关闭的 listener（connection refused）；
等摘除 250ms 后停收，最后 1 个请求在 350ms 完成，Shutdown 只多等了 40ms。
```

说明：程序不打印实际退出耗时（`Shutdown` 内部轮询空闲连接会多几毫秒到几十毫秒），只打印可手算的计数与逻辑时间线，因此跨机器稳定；计数结果与手算 `EOF=2, connection refused=4`、`6/0` 对齐。

## 生产版跑法

先构建两个 Linux 静态二进制并上传到远程自建目录（只创建 `/root/luban557-20261217/`，脚本退出时清理 `luban557-*` 容器与 `luban557-net` 网络）：

```bash
# 本机 Go 1.24+，交叉编译 linux/amd64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o production/bin/app production/app/main.go
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o production/bin/loadgen production/loadgen/main.go
# 上传 production/{app,loadgen,bin,nginx-*.conf,run-remote.sh} 到 /root/luban557-20261217/production/ 后，在远程执行：
sh /root/luban557-20261217/production/run-remote.sh
```

拓扑与时间线：`nginx:1.27-alpine` 监听 `18080/tcp`（远程只绑主机 `127.0.0.1:35791`，避开同机其它实验占用的 18080/18081 端口），upstream 指向 `luban557-old:8080`；`alpine:3.20` 里跑 `/app`，另有 `luban557-new` 等切流。压测 4.2s × 每 50ms = 84 个请求；SIGTERM 在压测开始 +600ms 发（Docker API，避免 docker CLI 启动抖动）；SIGTERM 后 3.0s 把 nginx 配置切到 `luban557-new` 并 HUP 重载（模拟 D=3s）。

关键结果（原始回显在 `raw/00`–`raw/05`）：

| 场景 | 设置 | 压测结果 | 退出码 / 其他 |
|---|---|---|---|
| A 优雅停机 | `GRACE_WAIT=3.5s`、`DRAIN_TIMEOUT=5s`，D=3s | `200=84`（`old=78 new=6`），失败 0（0.0%） | `0`；日志：1.32s 收到 SIGTERM → 4.82s 停收/排空 → 退出 |
| B 立刻退出反例 | `NAIVE=1`，收到 SIGTERM 立即 `srv.Close()` | `200=20 502=2 504=62`，失败 64（76.2%） | `0`（进程「正常退出」但用户看到 5xx） |
| C 失败路径 1：宽限期不足 | `docker stop -t 1`，应用仍在等 3.5s | `200=37 502=4 504=43`，失败 47（56.0%） | `137 old_oom=false`（SIGKILL） |
| D 失败路径 2：排空超时 | `GRACE_WAIT=500ms DRAIN_TIMEOUT=100ms`，慢请求 `ms=1500` | 慢请求 `http_code=502` | `1`；日志 `排空超时：context deadline exceeded（在途=1 被截断）` |
| E 可退：坏配置 → 恢复 | upstream 写成 `luban557-oldx:8080` | 坏配置 `nginx -t` rc=1、reload rc=1，此时 `curl` 仍 200；恢复后 `nginx -t` rc=0、reload rc=0、200 | 旧 worker 继续服务，零中断回退 |

原始文件对应：`00-env.txt`（OS/Docker/镜像）、`01-graceful-*`（A）、`02-naive-*`（B）、`03-kill-*`（C）、`04-drain-*`（D）、`05-rollback.txt`（E）。

## 假设与浮动说明

- 远程验证当天宿主机负载较高（load average 一度 24），精确时间线用 Docker API 直接发信号并基于应用自身日志记录，不依赖 `docker` CLI 启动速度；压测状态计数每次会有 ±2 个请求的抖动，失败率结论不变。
- 原理版把时间缩到毫秒只影响时间轴，不影响 `net/http`、`SIGTERM`、`Shutdown` 的真实行为；客户端故意 `DisableKeepAlives: true`，keep-alive 场景由生产版 nginx 覆盖。
- 生产版用 `nginx` HUP 重载模拟 LB 摘流量，D 由脚本固定在 SIGTERM 后 3.0s；真实 K8s 的 Endpoints 传播、kubelet preStop 顺序不在本轮 Docker 环境内，未在 K8s 集群验证，上线前需在自己环境实测 D。
- 脚本只创建/删除 `luban557-old`、`luban557-new`、`luban557-nginx` 容器与 `luban557-net` 网络，不碰同机其它容器；远程临时目录 `/root/luban557-20261217`、`/root/luban557*.tgz` 在 raw 下载完成后已删除。
