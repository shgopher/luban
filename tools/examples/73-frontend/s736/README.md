# s736：73.6 AI 辅助前端的验收 fixture

对应节：[73.6 AI 辅助前端：AI Slop、六个 Skill、验收门禁](../../../../v2/L4-组件与技术/73-前端与客户端架构/73.6-AI辅助前端.md)

这个目录有两层：原理版只用 Node 内置模块做正则检查；生产版用 Playwright + axe-core 在真实 Chromium 里跑 5 组验收。两层用同一组输入（`site/slop.html` 与 `site/fixed.html`），输出可以直接对拍。

| 路径 | 是什么 |
|---|---|
| `site/slop.html` | AI Slop 对照组：紫渐变、Inter、居中 Hero、3 张卡片、emoji 图标、32px 按钮、无 reduced-motion、无焦点陷阱 |
| `site/fixed.html` | 加禁令和 token 后的对照页：左对齐、2 张卡片、44px 按钮、`prefers-reduced-motion`、焦点陷阱 / Esc / 焦点返还 |
| `site/fail-no-label.html` | 失败路径 1：删掉关闭按钮的 `aria-label`，弹层打开后 axe 报 `button-name` |
| `site/fail-no-trap.html` | 失败路径 2：键盘事件绑错名字，Tab 会跑出弹层且 Esc 不关 |
| `principle/slop-lint.mjs` | 原理版：8 条正则规则，零依赖 |
| `production/gate.mjs` | 生产版：Playwright 1.49.1 + axe-core 4.10.2，5 组检查 + strict/warn 模式 |
| `production/package.json` | 钉死依赖版本 |
| `raw/principle.txt` | 原理版在 `node:22-bookworm-slim` 容器里的真实输出（8 命中 vs 0 命中，exit=1） |
| `raw/prod-slop.txt` | 生产版对 `slop.html` 的输出（5 组全挂，exit=1） |
| `raw/prod-fixed.txt` | 生产版对 `fixed.html` 的输出（5 组全过，exit=0） |
| `raw/prod-fail.txt` | 两条失败路径的真实输出（exit=1） |
| `raw/prod-rollback.txt` | `GATE_MODE=warn` 演练/回滚输出（exit=0） |

## 跑法

原理版（不需要装依赖）：

```bash
node tools/examples/73-frontend/s736/principle/slop-lint.mjs \
  tools/examples/73-frontend/s736/site/slop.html \
  tools/examples/73-frontend/s736/site/fixed.html
```

生产版（Linux 容器，镜像与版本钉死）：

```bash
docker run --rm -v "$PWD/tools/examples/73-frontend/s736:/work" -w /work/production \
  mcr.microsoft.com/playwright:v1.49.1-jammy \
  sh -c 'npm i --no-audit --no-fund && node gate.mjs fixed.html'
# 把 fixed.html 换成 slop.html 应返回 1；GATE_MODE=warn node gate.mjs slop.html 返回 0
```

## 原始输出与浮动说明

- 原始输出在 `raw/`，由 2026-12-18 的远程 Ubuntu 24.04 主机 Docker 29.10.2 生成：
  Node v22.12.0 / Playwright 1.49.1 / Chromium 131.0.6778.33 / axe-core 4.10.2。
- `axe` 的违规计数可能随 axe-core 版本变化；`raw/` 锁的是 4.10.2 的输出。
- 触控高度、reflow 的 `scrollWidth` 与字体、Chromium 版本有关；本机复跑若数字不同，以同版本容器的输出为准。