# 27.1 单体架构的适用性 · 可运行代码

对应正文：[27.1 单体架构的适用性](../../../v2/L2-架构风格/27-单体与模块化/27.1-单体架构的适用性.md)。

两层演示：

- **原理版** `principle/main.go`：把共享发布通道算成 M/M/1 排队。给定每团队每天 2 次发布、每次 20 分钟窗口，算出临界团队数 36，并逐行打印不同团队规模下的到达率 λ、利用率 ρ、平均排队 Wq。
- **生产版** `production/main.go`：release-gate 体检工具。读团队发布统计 TSV，算 ρ 并给出“继续单体 / 优化窗口 / 准备拆分 / 必须拆分”分级建议，用退出码当 CI 门禁；`observe` 模式只告警不拦截（可退）。

## 跑法

本机 Go 1.27.1（darwin/arm64）。示例区不放 go.mod，单文件程序用 `GO111MODULE=off` 直接编译/运行。

原理版：

```bash
cd principle
GO111MODULE=off go run main.go
```

生产版：

```bash
cd production
GO111MODULE=off go build -o release-gate .
./release-gate pubs-small.tsv check     # ρ=0.08 继续单体，rc=0
./release-gate pubs-large.tsv check     # ρ=0.67 优化窗口，rc=0
./release-gate pubs-hot.tsv check       # ρ=0.83 准备拆分，rc=1
./release-gate pubs-over.tsv check      # ρ=1.33 必须拆分，rc=1
./release-gate pubs-over.tsv observe    # 可退：同样告警但 rc=0
./release-gate pubs-bad.tsv check       # 列数错，rc=3
./release-gate pubs-zero.tsv check      # 窗口为 0，rc=3
./release-gate no-such.tsv check        # 文件不存在，rc=3
```

## 真实输出

- `raw/principle-raw.txt`：原理版完整输出（含手算核对行）。
- `raw/production-raw.txt`：生产版 9 个场景完整输出（5 个分级 + observe 可退 + 3 条失败路径），每条带真实退出码。

关键读数（可直接和正文对拍）：

| 项 | 值 |
|---|---|
| 服务率 μ | 1/20 = 0.05 次/分钟 |
| 临界团队数 | μ×1440/2 = 36 |
| 24 团队手算 | λ=0.03333, ρ=0.67, Wq=40.0 分钟 |
| 30 团队 check | ρ=0.83 → 准备拆分，rc=1 |
| 48 团队 check / observe | ρ=1.33 → 必须拆分，rc=1 / 可退 rc=0 |
| 三类失败 | 列数错 / 窗口 0 / 文件不存在，均 rc=3 |

## 浮动说明

- 排队时间 Wq 是按 M/M/1 公式 `ρ/(μ−λ)` 算的确定性结果，同输入逐字一致。
- 退出码是本程序真实 `os.Exit` 值：判定拦截 1、数据错误 3、正常/观察 0。注意用 `go run` 时外层会把非 0 退出码包装成 1 并打印 `exit status N`，所以复现退出码请用 `go build` 后的二进制。
- 36 是模型临界点（每团队每天 2 次、每次 20 分钟的假设下），不是所有团队的普适阈值。

## 边界

- TSV 是示意输入格式；真实接入要换成 CI 系统导出的发布统计，计算逻辑不变。
- 模型假设到达与服务时间随机（M/M/1），真实发布更规律，结论只取量级。
