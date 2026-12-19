# s735/gate：前端测试与质量门禁的实测 fixture

[73.5 前端发布与灰度](../../../../../v2/L4-组件与技术/73-前端与客户端架构/73.5-前端发布与灰度.md) 增补节「前端测试与质量门禁」的配套示例。

| 路径 | 是什么 | 支撑哪一节 |
|---|---|---|
| `src/app.js` | 正常模块（格式化、折扣），gzip 后 257 B，过预算 | 门禁第 1、2 层 |
| `src/checkout.js` | 坏提交：超预算、带 41 处 `console.log`、一条单测会挂 | 门禁三层全挂 |
| `tests/app.test.mjs` | 2 条单测，全过（`node:test` 内置，无依赖） | 通过路径 |
| `tests/checkout.test.mjs` | 2 条单测，第 4 条故意挂（`19900` 算成了 `19800`） | 失败路径 |
| `budget.json` | 体积预算：`src/app.js` 600 B、`src/checkout.js` 400 B；禁用模式 `console.log` | 第 2、3 层 |
| `tools/gate.mjs` | 门禁脚本：`node --test` + gzip 体积预算 + 禁用模式，任何一层 FAIL 就 `exit 1` | 全文 |
| `run.sh`、`raw/00-env.txt`、`raw/01-gate.txt`、`raw/02-app-only.txt` | 一键复跑、环境、真实回显 | 全文 |

## 跑法

```bash
cd tools/examples/73-frontend/s735/gate
./run.sh        # 会打印门禁输出并以 exit 1 结束（示例故意留了坏提交）
```

## 实测结论（2026-12-19，本机 macOS arm64 / Node v22.23.2）

- 单元测试：通过 3、失败 1，退出码 1（`not ok 4 - sum 应付等于 19900 分`）；只跑 `tests/app.test.mjs` 时 2 条全过（`# pass 2 / # fail 0`）。
- 体积预算（gzip 后）：`src/app.js` 257 B / 600 B（余 343 B）PASS；`src/checkout.js` 519 B / 400 B（超 119 B）FAIL。
- 禁用模式：`src/app.js` 0 处 PASS；`src/checkout.js` 出现 `console.log` 41 处（L3、L4…）FAIL。
- 门禁结论：`不通过（3 层失败），exit=1`。
