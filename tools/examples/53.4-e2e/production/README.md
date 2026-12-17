# 生产版：Playwright 真浏览器 E2E

被测服务与用例，跑法见 [上级 README](../README.md#生产版-production)。

- `app/server.js`：真实 node HTTP 服务（订单页 + 支付 API）。`BREAK_BACKEND=1` 注入"接口谎报已支付、库里不变"的假阳性；URL 加 `?v2=1` 模拟前端改版把按钮挪行。
- `playwright.config.js`：钉死 `retries: 0`、`trace: 'retain-on-failure'`、单 worker。
- `tests/buy.spec.js`：稳定版——API 造数 + 按角色点按钮 + 页面与后端双断言。
- `tests/brittle.spec.js`：脆弱版——nth-of-type 绑结构 + 固定 sleep + 只断言页面文字。
- `run_all.sh`：容器内跑四种现场 + 可退 + trace 清单，输出写到 `/tmp/run-all.txt`。

真回显见 [raw/](../raw/README.md)。
