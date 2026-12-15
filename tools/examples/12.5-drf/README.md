# 12.5-drf：DRF 原理版（不依赖任何中间件）

[12.5-公平调度算法](../../../v2/L0-运行时底座/12-集群资源调度/12.5-公平调度算法.md) 的原理版配套代码：12 核 / 24 GiB、A(1,4) / B(3,1) / C(2,2)，单文件 `go run` 就能跑。

```bash
cd tools/examples/12.5-drf
go run . > raw.txt
```

真实输出见 [raw.txt](raw.txt)（23 行）：单任务主导份额、DRF 六步分配序列、终局份额、DRF / 均分 / FIFO 三策略对比。

两台机器逐字一致：本机 `go1.27.1 / darwin/arm64 / Apple M1` 与远端 `go1.24.5 / linux/amd64` 的输出 sha1 都是 `259a426d76e2c1ee0626fcfe64a0feab6eb412f8`。这个程序没有时间、随机数和外部依赖，所以同一份输入哪里跑都一样。

生产版在 [`../12.5-drf-prod/`](../12.5-drf-prod/README.md)，需要 Linux cgroup v2 与 root，远端实测。两层用的是同一套算法，但容量与任务形状是另一组数据（1 核 / 512 MiB，100/300/200 毫核），正文已明确标注。
