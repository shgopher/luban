# 第 52 章概论示例：六把尺子

对应稿件：[第 52 章 持续集成 · 概论](../../v2/L5-工程效能/52-持续集成/0-概论.md)。

## 跑法

```bash
cd tools/examples/52-overview
GO111MODULE=off go run main.go
```

远程 Ubuntu 原生：

```bash
ssh root@<host>
cd /root/luban520-20261216
go build -o overview-static main.go
./overview-static
```

远程 Docker（宿主编译静态二进制，容器只执行；容器 `--rm`）：

```bash
docker run --rm --network none \
  -v /root/luban520-20261216:/w -w /w \
  alpine:3.20 ./overview-static
```

## 真实输出

本机 go1.27.1（macOS）、远程 Ubuntu 24.04.1 的 go1.24.5 原生、远程 Docker 29.10.2 的 `alpine:3.20` 容器，六行输出逐字一致：

```text
[1] 复用：19.5 分钟 → 6.5 分钟；命中 90% 时 7.2 分钟
[2] 分层：L0 5ms → L2 4000ms（800 倍）；vet 0 条，staticcheck 2 条
[3] 降噪：17 条模块告警 → 0 条可达；exit 0 vs 3
[4] 排队：λ=25/h，8 台，理论 ρ=0.89；500 测试 flake 0.1% → 39.4% 随机红
[5] 门禁：cov=35.7，门槛50→FAIL(exit1)，门槛30→PASS(exit0)，漏报→MISS(exit1)
[6] 复现：10 条规范生成 2 个文件；-check 0 / 手改 1 / 重生成 0
```

六行输出的 sha1 都是 `cca9689126862883053b580994a19668621e833b`。原始回显见 `raw/local.txt` 与 `raw/remote-native-docker.txt`。

## 输入口径

- `[1]`：52.1 的六步模型，缓存只作用于 deps 3 分钟与 compile 4 分钟；unit 分 4 片，汇总固定 0.3 分钟。
- `[2]`：52.2 的真实量级（gofmt 约 5 ms、staticcheck 约 4.0 s）与 `coupon.go` 的 vet 0 条 / staticcheck 2 条。
- `[3]`：52.3 的 `govulncheck` 同一依赖两种入口，模块级 17 条而可达 0 条，退出码 0；可达入口退出码 3。
- `[4]`：52.4 的解析模型，λ=25/h、8 台 runner、期望服务 17.14 分钟；flake 由 `1-(1-0.001)^500` 算出。
- `[5]`：52.5 真实覆盖率 35.7，规则从 50 改到 30 不改代码；缺失指标按失败处理。
- `[6]`：52.6 的 10 条常量生成 2 个文件，`-check` 一致、手改漂移、重新生成三个退出码。

## 浮动说明

六行只做算例，不含系统时间、网络、随机数；换 Go 小版本也不会漂。各节生产层的真实耗时、工具版本和失败路径仍在各自示例区，不在本目录重复。

## 远程清理

本次只在远程创建 `/root/luban520-20261216/` 与其中文件，容器全部 `--rm`。未删除远程既有容器、镜像、网络或目录；需要清理该目录时请先人工确认。
