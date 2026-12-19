# data-intel-overview：第八篇 · 应用层之一：数据与智能 · 篇概论（三把尺子）

对应正文：[第八篇 · 技术 · 应用层之一：数据与智能 · 概论](../../../v2/L4-组件与技术/0-概论-数据与智能.md)。

这一篇的篇概论只留一个合并演示：三把尺子（口径账、代价账、上线账）的输入全部写死在 `main.go` 里，只用 Go 标准库，不读文件、不联网、不取系统时间。`pass@k` 的固定输入与 [64.9 原理版](../64.9-llm-eval-guardrail/principle/passk/main.go) 一致，bootstrap 用 `math/rand` 固定种子 42。

## 怎么跑

需要一台装了 Docker 的 Linux 机器（本次实测：远程 Ubuntu 24.04.1 LTS，内核 `Linux 6.8.0-48-generic x86_64`，Docker 29.10.2，镜像 `golang:1.27.1-bookworm`）。本机不需要装 Go。

```bash
cd tools/examples/data-intel-overview
docker run --rm --network none -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'go version; gofmt -l .; GO111MODULE=off go vet main.go && echo VET_OK; GO111MODULE=off go run main.go'
```

## 真实回显

见 [`raw/remote-docker.txt`](raw/remote-docker.txt)（远程 Ubuntu 24.04.1 / Go 1.27.1 linux/amd64 / Docker 29.10.2 实跑）。`gofmt -l .` 无输出，`go vet` 通过，同一条命令重跑一轮，正文各行数字一致。

正文引用的数字与回显逐字对应：

- 尺子一（口径账）：1206 − 984 = 222 万元；1970 对 1020 虚高 93.1%；毛 310 → 净 100，退款率 67.74%；批流差 144 万元（0.40%，1,435,500 元/小时 ≈ 3,445 万元/天）；水位 30 秒 7 条（丢 3 条）；特征穿越 3/5（60%）→ 1/5（20%）→ 0/5（0%）。
- 尺子二（代价账）：20 万条 ÷ 2000 key ÷ 4 分区 = 25 条/key/分区；groupByKey 20 万条 对 reduceByKey 8000 条 = 25.0×，实测 17,551,278 B 对 37,723 B = 465.3×；关键路径 20、makespan 30/22/20/20；延迟预算 200 = 10+20+30+20+120，链路 70 → 精排 80ms 时 120（余量 0）→ 砍候选后 80（余量 40）；KV Cache 0.50 / 2.50 / 0.31 MiB/token，decode 下界 7.0 / 70.0 / 70.0ms。
- 尺子三（上线账）：基线 2%、提升 5% 每组 314,847 人（提升 10% 为 80,587 人），DAU 100 万放 10% 流量需 6.3 / 1.6 天；延迟转化第 1 天 lift −0.51、第 7 天 +0.20；金丝雀 2.55% → 全量 21.25% → 回滚 0.80%；pass@1 0.670、pass@5 0.900、95% CI [0.510, 0.820]。

> 这些是教学用的合并演示，不是线上案例；真实系统的数字要按各章概论里的方法实测标定。