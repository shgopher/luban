# 22.7 成员管理与 SWIM · 示例区

对应正文：[22.7 成员管理与 SWIM](../../../v2/L1-分布式原理/22-故障模型与理论边界/22.7-成员管理与SWIM.md)。

## 原理版

纯 Go 标准库，离线可跑，不依赖 memberlist：

```bash
cd principle
GO111MODULE=off go vet main.go
GO111MODULE=off go run main.go   # 输出见 ../raw-principle-local.txt
```

三个场景分别验证：A–C 直连丢包但 B 间接探测成功（5 条消息，C 仍 alive）；C 被怀疑后自证 alive@2（9 条）；C 崩溃后窗口到期升 view 到 2、C 变 dead（8 条）。

## 生产版

真实组件 `github.com/hashicorp/memberlist v0.5.4`，本机 Go 1.27.1 / darwin/arm64，依赖版本钉在 `production/go.mod` 与 `go.sum`：

```bash
cd production
GOPROXY=https://goproxy.cn,https://proxy.golang.org,direct go build -o /tmp/swimprod .
/tmp/swimprod -scenario crash -base-port 27946
/tmp/swimprod -scenario rejoin -base-port 27946
/tmp/swimprod -scenario bad-join -base-port 27946
/tmp/swimprod -scenario bad-bind -base-port 27946
```

真实输出见 `../raw-production-local.txt`：加入 3 节点、崩溃后 `members=2`、重入后 `members=3`；失败路径 `bad-join`（不可达地址报错）与 `bad-bind`（同端口重复绑定失败）；每个场景结束统一 `Shutdown()`，不落盘、不留监听端口。

演示参数（100ms 探测间隔等）为加速值，不是生产推荐配置；生产应按 RTT 与误判预算另设。
