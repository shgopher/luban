# s731/design：设计系统与组件库治理的实测 fixture

[73.1 前端架构](../../../../../v2/L4-组件与技术/73-前端与客户端架构/73.1-前端架构.md) 增补节「设计系统与组件库治理」的配套示例。

| 路径 | 是什么 | 支撑哪一节 |
|---|---|---|
| `tokens.json` | 设计令牌：color（10 个）、space（4 个）、radius（2 个）、font（5 个），外加 6 对 `contrastPairs` | 生成 / 对比度 |
| `components/button.css` | 反例：写死 `#d1d5db`、`#dc2626` 两处 | 漂移检查 |
| `components/card.css` | 反例：引用 tokens 里没有的 `var(--radius-lg)` | 漂移检查 |
| `components/modal.css` | 正例：全走 token，0 违规 | 漂移检查 |
| `tools/tokens.mjs` | 纯 Node 治理脚本：拍平生成 `out/tokens.css` / `out/tokens.js`、WCAG 对比度体检、组件漂移扫描（去掉 CSS 注释再扫，保留行号） | 生成 / 对比度 / 漂移 |
| `out/` | 生成产物（`tokens.css` 21 个变量、`tokens.js`） | 生成 |
| `run.sh`、`raw/00-env.txt`、`raw/01-tokens.txt` | 一键复跑与真实回显 | 全文 |

## 跑法

```bash
cd tools/examples/73-frontend/s731/design
./run.sh      # 等价于 node tools/tokens.mjs
```

## 实测结论（2026-12-19，本机 macOS arm64 / Node v22.23.2）

- 生成：`tokens.json` 拍平为 **21** 个 CSS 变量 → `out/tokens.css` / `out/tokens.js`。
- 对比度（WCAG AA 正文门槛 4.5）：正文 14.68、次要文字 4.83、弱提示 **2.54（FAIL）**、主按钮 5.17、危险按钮 4.83、surface 正文 14.03；6 对里 1 对不达标。
- 组件漂移：`button.css` 写死色值 2 处（L7 `#d1d5db`、L12 `#dc2626`）、`card.css` 未定义变量 1 处（L5 `--radius-lg`）、`modal.css` 0 处；合计写死 2 处、未定义 1 处。
