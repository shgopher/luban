# 68-overview · 第 68 章风控「六道决策」

对应概论：[第 68 章 风控 · 概论](../../../v2/L4-组件与技术/68-风控/0-概论.md)

把 68.1–68.6 六节**原理版**的同一组输入搬进一个 Go 程序，每节一行输出，用来对拍「概论里的六行」与各节原理版是否仍一致。只用标准库：不读文件、不连数据库、不取当前时间、不发网络请求。

## 文件

- `main.go`：六段决策全部代码（`decide1Latency` … `decide6Threshold`）。
- `raw/00-env.txt`：远程实测环境记录。
- `raw/docker-run-2026-12-18.log`：远程 Ubuntu 服务器 Docker 里的原始回显。
- `raw/01-cleanup.txt`：验证后的远程清理记录。

## 跑法（在仓库根目录）

```bash
cd tools/examples/68-overview
GO111MODULE=off go run main.go
```

`GO111MODULE=off` 是告诉 Go 不用模块模式、直接按单文件编译；程序不含 `go.mod`，也不需要联网拉依赖。

本地检查与远程验证（容器跑完即删，断网，钉死镜像）：

```bash
gofmt -l main.go              # 无输出
GO111MODULE=off go vet main.go
GO111MODULE=off go run main.go

# 远程 Ubuntu 服务器上（/tmp/luban680-src 里只有 main.go）
docker run --rm --network none -v /tmp/luban680-src:/w -w /w \
  golang:1.27.1-bookworm \
  sh -c 'go version; gofmt -l main.go; GO111MODULE=off go vet main.go && echo VET_OK; GO111MODULE=off go run main.go; echo GO_RUN_RC=$?'
```

本次验证环境：`Ubuntu 24.04.1 LTS`（`Linux 6.8.0-48-generic x86_64`），`Docker version 29.10.2, build 57d3ebd`，镜像 `golang:1.27.1-bookworm`（`sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66`），容器内 `go version go1.27.1 linux/amd64`。原始回显见 [raw/docker-run-2026-12-18.log](raw/docker-run-2026-12-18.log)：`gofmt -l` 无输出、`VET_OK`、`GO_RUN_RC=0`、`docker_rc=0`。跑完已删除远程 `/tmp/luban680-src` 与 `/tmp/luban680-gocache`，容器用 `--rm` 自动清理（检查计数 `0`，见 [raw/01-cleanup.txt](raw/01-cleanup.txt)）。

## 真实输出

```text
第 68 章 风控 · 六道决策（与 68.1–68.6 每节的原理版同一组输入）

[1]  风控系统架构：手算样本 固定7.0+指纹3.1+名单1.4+规则4.2+模型85.0 → 无分段deadline 100.7ms（>100ms预算）；分段deadline 78.7ms（模型60.0+3.0兜底，降级=true，模型超时=true）；六段静态P99合计=47ms≤100ms
[2]  规则引擎：请求 amount=60000 newDevice=true black=false → 检查顺序=R1→R3；命中=R3（单笔超限，优先级30）→ reject，短路；R4 条件也成立但被短路未检查
[3]  实时特征与决策：now=300 window=300 → 窗口[0,300] 笔数=5 金额=1500（判据 笔数>5 或 金额>1000 → 触发频次规则）；对照 漏 ts<=now 笔数=6 金额=2400；左边界开区间 笔数=4 金额=1400
[4]  名单与画像：4 条请求 → u1001/dev-1234/ip-10.0.0.7 命中黑名单 → 直接拒绝；u2001/dev-5678/ip-10.0.0.7 命中白名单 → 放行（跳过后续规则）；u3003/dev-9abc/ip-10.0.0.7 命中灰名单 → 降额或加验证；u3003/dev-9abc/ip-10.0.0.8 未命中名单 → 进入规则引擎
[5]  设备指纹：4 台设备阈值=0.60 → 6 对相似度 d1-d2=0.83(连边)、d1-d3=0.25(不连边)、d1-d4=0.50(不连边)、d2-d3=0.22(不连边)、d2-d4=0.67(连边)、d3-d4=0.29(不连边)；并查集聚簇 簇1=d1 d2 d4，簇2=d3
[6]  误杀与漏杀的权衡：10 个样本（8 好 2 坏，误杀20元/漏杀300元） → t=0.30 FP=6 FN=0 通过率=20% 成本=120；t=0.50 FP=4 FN=0 通过率=40% 成本=80；t=0.70 FP=2 FN=1 通过率=70% 成本=340；t=0.90 FP=0 FN=2 通过率=100% 成本=600 → 最低成本阈值=0.50 成本=80

六行都来自同一套输入：从六段流水线到成本阈值，把“怎么判”和“判得准不准”连成一条线。
```

## 每行对应哪一节

| 行 | 对应节 | 同源输入 | 单独复算 |
|---|---|---|---|
| `[1]` | [68.1 风控系统架构](../../../v2/L4-组件与技术/68-风控/68.1-风控系统架构.md) | 指纹 3.1 / 名单 1.4 / 规则 4.2 / 模型 85.0 / 固定 7.0 ms；六段静态 P99 1+2+8+5+25+6 | `tools/examples/68.1-latency/main.go`、`tools/examples/68.1-riskbudget/main.go` |
| `[2]` | [68.2 规则引擎](../../../v2/L4-组件与技术/68-风控/68.2-规则引擎.md) | 请求 amount=60000、newDevice=true、black=false；R1(10) / R3(30) / R4(40) | `tools/examples/68.2-ruleengine/principle/main.go` |
| `[3]` | [68.3 实时特征与决策](../../../v2/L4-组件与技术/68-风控/68.3-实时特征与决策.md) | now=300、window=300；事件 0/60/120/240/300/600 秒 | `tools/examples/68.3-featurewin/main.go` |
| `[4]` | [68.4 名单与画像](../../../v2/L4-组件与技术/68-风控/68.4-名单与画像.md) | 黑 u1001、白 u2001、灰 ip-10.0.0.7（未过期）与 ip-10.0.0.8（已过期）；4 条请求 | `tools/examples/68.4-listmatch/main.go` |
| `[5]` | [68.5 设备指纹](../../../v2/L4-组件与技术/68-风控/68.5-设备指纹.md) | d1–d4 四组信号集合、阈值 0.60、Jaccard + 并查集 | `tools/examples/68.5-devfp/principle/main.go` |
| `[6]` | [68.6 误杀与漏杀的权衡](../../../v2/L4-组件与技术/68-风控/68.6-误杀与漏杀的权衡.md) | 10 个样本（8 好 2 坏）、阈值 0.30/0.50/0.70/0.90、误杀 20 元 / 漏杀 300 元 | `tools/examples/68.6-threshold/principle/main.go` |

## 哪些数会漂

程序里没有随机数、没有当前时间，也不依赖并发调度，六行数字都是固定的；在远程 1 核机器上重跑应逐字一致（第 5 行相似度按 `%.2f` 输出，0.833→0.83、0.667→0.67）。

## 边界

- 这里只做**原理版对拍**：不连 Redis / 规则引擎组件，不涉及各节生产版的键设计、Lua 脚本、版本发布、失败路径和回滚命令；那些以 68.1–68.6 各节文章与各自示例目录为准。
- 六行里的数如果与某节原理版对不上，以**该节原理版的原始回显**为准，并回头改概论，而不是反过来改原理版凑数。
- 开篇「0 点大促」是注明化名的典型场景，不是真实事故记录；其中数字来自六节样例与上面这段程序的真实输出。