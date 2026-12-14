# 15.0 第 15 章概论：五笔整数账

对应节：[第 15 章概论](../../../v2/L0-运行时底座/15-语言运行时/0-概论.md)。

## 跑法

前置：Go 1.21+（本机实测 Go 1.27.1 / darwin arm64，远程 Go 1.24.5 / linux amd64）。无需联网、无需第三方包。

```bash
cd tools/examples/15.0-overview
go vet ./...
go run .
```

## 真实输出

五笔账 7 行，两端逐字一致（除首行 `go version` 各报各的环境）：

```text
[1] 调度：GOMAXPROCS=16, cgroup CPU 配额=2 核, 错配=8 倍（16 个 P 抢 2 核额度）
[2] 栈：起点 2048B，翻倍到 1048576B 需 9 次扩容（64 位上限约 1GB 另算）
[3] 分配：逃逸返回指针 1 次/16B；1024 元素预分配 2 次 vs 从 nil 扩容 13 次（差 11 次）
[4] GC：GOGC=50, 存活=8MiB 根=2MiB, 目标堆=13MiB
[4] GC：GOGC=100, 存活=8MiB 根=2MiB, 目标堆=18MiB
[4] GC：GOGC=200, 存活=8MiB 根=2MiB, 目标堆=28MiB
[5] 采样：100Hz 每 10ms 一眼, 30 秒约 3000 个样本；goroutine 等 IO 时不在 CPU 上，采不到
```

账行 sha1：`b0cfd06996b16476da75e8e21ae2816e0331d5a3`（`raw/local.txt` 与 `raw/remote-ledger.txt` 相同）。

- `raw/local.txt`：本机 `go version` + 完整输出。
- `raw/remote.txt`：远程 `go version` + 完整输出。
- `raw/remote-ledger.txt`：远程去掉版本行后仅账行，用于与本机做逐字对比。

## 浮动说明

这五笔全是写死输入的确定性算例：倍数与次数不随机器漂移，两端 sha1 相同。它们是概念尺子，不是生产监控值——真实服务的配额、栈深、分配次数与目标堆随负载变，具体数要在各自主场节（15.1–15.5）按实测口径重跑。

## 远程验证环境

用户提供的 `root@189.24.91.75`，公钥方式连接；只在 `/tmp/luban150-verify-*` 新建目录上传源码并取回回显，未删除、未覆盖远程任何已有对象。
