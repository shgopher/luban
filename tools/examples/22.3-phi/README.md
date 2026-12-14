# 22.3-phi：故障检测器与 φ 值

对应 [22.3 故障检测器与 φ 值](../../../v2/L1-分布式原理/22-故障模型与理论边界/22.3-故障检测器与φ值.md) 的两层演示。

## 原理版：固定样本手算（20–40 行）

```bash
cd tools/examples/22.3-phi/principle
go run main.go | tee raw-principle.txt
```

输入是 8 条固定心跳间隔 `[480 520 490 530 500 510 470 540]`ms，先算 μ=505.0ms、σ=24.5ms，再算 φ(t)，最后二分反解 φ=3/8/12 的判定时刻。真实回显见 `raw-principle.txt`：

```text
样本 [480 520 490 530 500 510 470 540] → μ=505.0ms σ=24.5ms
t=500ms z=-0.204 Q(z)=0.5809 φ=0.24
t=750ms z=10.002 Q(z)=7.461e-24 φ=23.13
t=1000ms z=20.208 Q(z)=4.138e-91 φ=90.38
t=1200ms z=28.373 Q(z)=2.162e-177 φ=176.67
t=1600ms z=44.703 Q(z)=0 φ=400.00
φ=3 → t=580.7ms
φ=8 → t=642.5ms
φ=12 → t=677.3ms
```

`φ=400.00` 是程序对浮点下溢的显示封顶；数学上 z=44.7 时尾概率已经远小于最小 double，实现里通常返回 `+Inf`。封顶只影响打印，不参与阈值比较。

## 扩展仿真：长尾分布下名义 φ 与真实误判

```bash
cd tools/examples/22.3-phi
go run .
```

真实间隔按 LogNormal(中位数 500ms, σ_log=0.3) 生成，500 万次采样统计误判。回显见 `raw.txt`。原稿「100 节点、RTT 均值 50ms」那张表没有附生成脚本，本轮标为未验证；能复跑的是这一组。

## 生产版：真实 net/http 心跳 + φ 判定

一个 Go 二进制两种角色：`-role=target` 起真实 HTTP 心跳服务，`-role=monitor` 起子进程、按 100ms 轮询 `/healthz`、按 φ 决定摘不摘流量。端口固定 38123，预热 10 条，观察 2500ms。

```bash
cd tools/examples/22.3-phi/production
go build -o detector .
./detector -role=monitor -scenario=normal     # 正常：不摘流量
./detector -role=monitor -scenario=stall      # 长停顿：φ 越阈值，摘流量
./detector -role=monitor -scenario=down       # 端口无服务：冷启动判定
./detector -role=monitor -scenario=stall -dry-run  # 可退：只记录不动作
./detector -role=monitor -threshold=abc       # 失败路径：rc=2
./detector -role=monitor -scenario=weird      # 失败路径：rc=3
```

本机 Go 1.27.1 / darwin/arm64 回显见 `raw-production-local.txt`，远程 Go 1.24.5 / Ubuntu 24.04.1（Linux 6.8.0-48-generic）回显见 `raw-production-remote.txt`。两端结论一致：normal 最大 φ<1 不动作，stall 与 down 触发动作，`-dry-run` 不动作，坏参数 rc=2，坏场景 rc=3。数值会随调度漂移，正文引用的是这两份回显里的本次读数。

生产版用的是另一组数据：真实回环 HTTP 心跳约 100ms 一次，而原理版是固定 500ms 附近的 8 条样本。两组数字不互相换算，只共用同一套 φ 公式。

## 静态检查

```bash
cd tools/examples/22.3-phi
(cd principle && go vet ./...)
(cd production && go vet ./...)
go vet ./...
```

本机与远程均为零输出。
