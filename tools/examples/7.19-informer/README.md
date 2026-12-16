# 7.19 Informer 与控制器工程化：可跑的控制器骨架

对应书稿：[7.19 Informer 与控制器工程化](../../../v2/L0-运行时底座/7-容器编排/7.19-Informer与控制器工程化.md)。

用 client-go 的 fake clientset + SharedInformerFactory + 真实 workqueue，验证控制器最关键的「三道闸门」。这是原理版演示：不连真实集群，数据在内存里，能独立跑、可直接 `go test`。

## 三层结构对应

| 层 | 书稿位置 | 本目录对应 |
|---|---|---|
| 骨架摘录 | 「控制循环的骨架」「调谐循环」两节 | `controller.go` 的 Run / worker / processNextItem / syncHandler |
| **原理版** | 「原理版」节 | `controller_test.go` 三条断言 + `go run` 演示输出 |
| **生产版** | 「生产版」节 | 下方 Docker 命令 + 上线前置清单（kubectl 命令给出但未接线实测） |

## 三条断言

| 断言 | 实现 | 观察量 |
|---|---|---|
| **WaitForCacheSync 之前不处理** | `TestRunWaitsForCacheSync`：先 `Run`、不启动 factory，100ms 内 `Attempts=0`；启动 factory 后才开始调谐 | `Attempts` |
| **失败走 AddRateLimited** | 第一次 `syncHandler` 返回 error，`processNextItem` 调 `AddRateLimited` | `NumRequeues` 从 0 变 1 |
| **成功走 Forget** | 第二次成功，`Forget` 把 `NumRequeues` 清零，队列清空 | `NumRequeues=0` 且 `Queue.Len()=0` |

## 跑法与版本

依赖钉在 `go.mod`：`go 1.26.0`、`k8s.io/client-go v0.37.3` 及配套依赖。

```bash
# 本机（Go >= 1.26）
go test -v ./...
go run .

# 干净 Docker 环境（--rm 跑完即删）
docker run --rm \
  -v "$PWD":/src -w /src \
  -e GOPROXY=https://goproxy.cn,direct -e GOSUMDB=off \
  golang:1.26-alpine sh -c 'go version && go test -v ./...'
```

## 真实回显

- 本机 Go 1.27.1 / darwin-arm64：`raw/local-go1.27-test.txt`（两条 PASS：0.21s / 0.12s；`go run` 输出 requeues 1→0）。
- 本地 Docker `golang:1.26-alpine`（go1.26.12）：见书稿「生产版」节的 docker 命令；回显存 `raw/docker-go1.26.txt`。
- 远程 Ubuntu 24.04 / Docker 29.10.2 / go1.26.12：`raw/remote-go1.26.txt`（同机交叉验证；该机 1 核 2G，首次编译 client-go 较慢）。

浮动说明：测试耗时（0.21s / 0.12s）随机器负载变化，稳定的是三条断言的结论与 `go run` 的 requeues 1→0、queue_len=0。

## 文件

| 文件 | 作用 |
|---|---|
| `controller.go` | Controller、Run / worker / processNextItem / syncHandler，以及 demo |
| `controller_test.go` | 两个断言：缓存同步门禁、AddRateLimited / Forget |
| `main.go` | 入口 |
| `raw/` | 各环境的真实回显存档 |

## 验证边界

- 这是最小骨架：`syncHandler` 只从 Lister 读对象，不做真实业务；真实控制器在 `IsNotFound` 分支要清理外部资源。
- `NewSharedInformerFactory(client, 0)` 第二个参数是 resyncPeriod；0 表示不周期重放。生产常用 30s~几分钟，并要在 `UpdateFunc` 里比较 `ResourceVersion`，否则 resync 会造成周期性热循环。
- `workqueue.DefaultControllerRateLimiter()` 起始退避 5ms，第二次调谐几乎立刻发生；示例用 `Requeued()` 通道在 `AddRateLimited` 处取样，避免读到被 `Forget` 清零后的值。
- 上线前置（CRD / ServiceAccount / RBAC / kubeconfig）的命令与预期报错写在书稿「生产版」，但验证环境没有可用目标集群，**未接线实测**——拿到集群后按命令逐条跑、把真实回显存进 `raw/` 即闭环。
