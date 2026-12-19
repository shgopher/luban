# 64.9 大模型评测与护栏 · 示例与真实回显

本目录是 [64.9 大模型评测与护栏](../../../v2/L4-组件与技术/64-机器学习系统/64.9-大模型评测与护栏.md) 配套的两层演示：**原理版**用三段不依赖任何服务的 Go 程序算清 pass@k、bootstrap 置信区间、judge 的 agreement / Cohen's kappa 与带原因码的护栏；**生产版**用真实组件 Promptfoo 0.128.0（离线自定义 JS provider）在远程 Ubuntu 的 Docker 容器里跑通正常评测、两条失败路径、修复与回退。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/passk/main.go` | 原理版一：20 个任务 × 5 次采样，算 pass@1 / pass@5 与 bootstrap 95% 置信区间 |
| `principle/judge/main.go` | 原理版二：judge 与人工判定对比，算 agreement、随机一致率与 Cohen's kappa |
| `principle/guardrail/main.go` | 原理版三：归一化 + 匹配 + 原因码的护栏演示（拦截空格拆开的注入与手机号） |
| `prod/provider.js` | 离线 provider：按 prompt 是否含 `10 days` 固定返回退款回答 |
| `prod/provider-leak.js`、`prod/provider-masked.js` | 模拟泄漏手机号 / 脱敏后的回答 |
| `prod/promptfooconfig.yaml` | 正常路径：2 个用例全过，exit 0 |
| `prod/promptfooconfig.broken.yaml` | 失败路径一：断言被改坏，1 passed / 1 failed，exit 100 |
| `prod/promptfooconfig.guardrail-leak.yaml` | 失败路径二：`not-regex` 输出护栏断言拦住 11 位手机号，exit 100 |
| `prod/promptfooconfig.guardrail-fixed.yaml` | 修复验证：换成脱敏 provider，同一条断言通过，exit 0 |
| `run.sh` | 一键复现：原理版 + 生产版全流程，回显写入 `raw/` |
| `teardown.sh` | 退场：删 `$WORK` 目录并检查残留 |
| `raw/principle-raw.txt` | 三段 Go 程序在 `golang:1.27.1-bookworm` 容器里的真实回显 |
| `raw/prod-main.txt` | Promptfoo 0.128.0 正常路径真实回显（2 passed (100%)，EXIT=0） |
| `raw/prod-fail-assert.txt` | 失败路径一真实回显（1 failed (50.00%)，EXIT=100） |
| `raw/prod-fail-guardrail.txt` | 失败路径二真实回显（1 failed (100%)，EXIT=100） |
| `raw/prod-guardrail-fixed.txt` | 脱敏后同一条护栏断言通过（EXIT=0） |
| `raw/prod-rollback.txt` | 回退到 `promptfooconfig.yaml` 复跑恢复 EXIT=0 |

## 怎么跑

只需要一台装了 Docker 的 Linux 机器（实测环境：远程 Ubuntu，内核 6.8.0-48-generic x86_64，Docker 29.10.2，1 核 CPU / 1968 MB 内存）。Go 跑在 `golang:1.27.1-bookworm`（Go 1.27.1）容器里，Promptfoo 跑在 `node:22-bookworm-slim`（Node 22.24.0，npm 10.9.9）容器里，不需要宿主机装 Go 或 Node，也不需要模型 API key。

```bash
cd tools/examples/64.9-llm-eval-guardrail
WORK=/tmp/luban649-work ./run.sh        # 原理版 + 生产版全流程，结果同时写入 raw/
WORK=/tmp/luban649-work ./teardown.sh   # 收尾：删工作目录并检查残留
```

- `run.sh` 只创建 `--rm` 临时容器，不碰机器上其它容器；`$WORK/tool` 用来装 `promptfoo@0.128.0`。
- 首次安装 promptfoo 会拉约 702 MB 的 `node_modules`，在 1 核 2 GB 的远程服务器上耗时约 18 分钟；`run.sh` 发现 `$WORK/tool/node_modules/.bin/promptfoo` 已存在时会跳过安装。命令里的 `--ignore-scripts` 用来跳过 npm 安装脚本，避免下载浏览器依赖。
- 所有输出直接写到 `raw/`，文章里引用的数字和报错都来自这些文件，可逐字对照。

## 实测结果速览（2026-12-18，远程 Ubuntu Docker）

- 原理版（`raw/principle-raw.txt`）：`go version go1.27.1 linux/amd64`；pass@1 = 0.670、pass@5 = 0.900、pass@1 95% CI = [0.510, 0.820]；agreement = 0.90（18/20）、随机一致率 pe = 0.74、Cohen's kappa = 0.62、分歧样本第 [9 18] 条；护栏 blocked=3/5（INJECTION=2, PII_PHONE=1）。
- 生产版正常路径（`raw/prod-main.txt`）：`✓ 2 passed (100%)`，`0 failed (0%)`，`EXIT=0`。
- 失败路径一（`raw/prod-fail-assert.txt`）：`✓ 1 passed (50.00%)`、`✗ 1 failed (50.00%)`，`EXIT=100`。
- 失败路径二（`raw/prod-fail-guardrail.txt`）：`✗ 1 failed (100%)`，响应含 `13800000001`，`EXIT=100`。
- 修复与回退：`raw/prod-guardrail-fixed.txt`（`[PHONE_REDACTED]`，`✓ 1 passed (100%)`，`EXIT=0`）与 `raw/prod-rollback.txt`（`✓ 2 passed (100%)`，`EXIT=0`）。
- 代码规范：三个 Go 文件在远程容器里 `gofmt -l` 无输出，`go vet` 通过。

## 说明与边界

- `provider.js` / `provider-leak.js` / `provider-masked.js` 是固定返回的离线替身，目的是验证评测配置、断言、退出码与回退流程本身可复现，**不验证真实模型能力**；正式评测把 `providers` 换成真实模型即可，断言与门禁不变。
- Promptfoo 是发布前的离线评测与护栏回归工具，不是线上实时护栏；线上拦截仍需在网关或模型服务前后接规则引擎、分类器或内容安全服务。
- 原理版护栏只做模式匹配与归一化，用来展示「原因码 + 规则版本 + 样本」的拦截记录；生产上需要规则、分类器、工具权限和人工复核组合。
- 实测机器同时跑着其它任务，安装耗时与 1 秒评测耗时仅代表这台 1 核服务器；换机器数字可能漂移，以 `raw/` 中同一轮回显为准。
- 验证完成后已删除远程 `/root/luban649` 工作目录（含 702 MB 的 `$WORK/tool`），未删除公共镜像 `golang:1.27.1-bookworm` 与 `node:22-bookworm-slim`，避免影响并行任务。