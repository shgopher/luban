# 53.4 端到端测试：示例区

对应正文：[53.4 端到端测试](../../../v2/L5-工程效能/53-测试与质量保障/53.4-端到端测试.md)。

两层演示：原理版用 Go 标准库起两个真 HTTP 服务演示"跨服务 E2E 怎么动"；生产版用 Playwright 1.49.1 起真 Chromium，跑四种现场（正常 / 前端改版 / 后端故障 / 假阳性）。

## 原理版 `principle/`

- 跑法：`cd principle && GO111MODULE=off go run main.go`（不装任何依赖）。
- 做什么：订单服务创建订单时真发 HTTP 调库存服务 `/reserve`；同时用 `math.Pow` 算 flake 乘法表。
- 真实输出：qty=2 → total=2000 断言 PASS；qty=0 → 400、qty=6 → 409（库存上限 5）两条失败路径；flake 表 n=3/10/20/30 → 全绿 85.7%/59.9%/35.8%/21.5%。
- 三端一致：本机 Go 1.27.1、远程 Ubuntu 24.04.1 / Go 1.24.5 原生、远程 Docker `alpine:3.20`（静态二进制）逐字一致，见 `raw/principle-native.txt` 与 `raw/principle-docker.txt`（diff 为空）。

## 生产版 `production/`

- 依赖：`@playwright/test@1.49.1` + 官方镜像 `mcr.microsoft.com/playwright:v1.49.1-jammy`（内置 Node 22.12.0 与 Chromium）。
- 跑法（容器内）：`npm install @playwright/test@1.49.1` 一次，然后 `sh run_all.sh`，全场景输出写到 `/tmp/run-all.txt`。
- 被测服务：`app/server.js`，真实 node HTTP 服务，`BREAK_BACKEND=1` 时接口谎报已支付但库不改（注入假阳性）；URL 加 `?v2=1` 模拟前端改版把按钮挪行。
- 三个用例：`tests/buy.spec.js`（稳定版：API 造数 + 按角色点按钮 + 页面/后端双断言）；`tests/brittle.spec.js`（脆弱版：nth-of-type 绑结构 + 固定 sleep + 只断言页面文字）。
- 四种现场真实退出码（见 `raw/production-run.txt`）：
  - 场景1 稳定版 + 正常后端 → `1 passed` / EXIT=0
  - 场景2 脆弱版 + 前端改版 v2 → `locator.click timeout` / EXIT=1
  - 场景3 稳定版 + 后端故障 → 后端断言 `Expected "paid" Received "created"` / EXIT=1（第二处断言抓住假阳性）
  - 场景4 脆弱版 + 后端故障 → `1 passed` / EXIT=0（假阳性：只断言页面文字被骗过）
  - 可退 `--grep '主链路'` → 能单独挑用例（在后端故障下仍红 EXIT=1，演示的是隔离能力）
- 失败留痕：`trace.zip` + 截图（`trace: 'retain-on-failure'`），`npx playwright show-trace <trace.zip>` 回放。

## 浮动说明

- 墙钟时间（如 `1 passed (13.1s)`）随机器的浮动；退出码、断言值、失败原因稳定可复现。
- flake 表与 total 断言是确定值，三端逐字一致。
- 验证优先用远程 Ubuntu + 远程 Docker（`--rm` / 本次容器即用即删）；未删除远程任何既有内容。
