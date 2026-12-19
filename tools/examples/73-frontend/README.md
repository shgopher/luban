# 73-frontend：前端架构的 fixture

[73.1 前端架构](../../../v2/L4-组件与技术/73-前端与客户端架构/73.1-前端架构.md)、[73.2 移动端架构](../../../v2/L4-组件与技术/73-前端与客户端架构/73.2-移动端架构.md)、[73.5 前端发布与灰度](../../../v2/L4-组件与技术/73-前端与客户端架构/73.5-前端发布与灰度.md)、[73.6 AI 辅助前端](../../../v2/L4-组件与技术/73-前端与客户端架构/73.6-AI辅助前端.md)、[73.7 浏览器渲染流水线与性能预算](../../../v2/L4-组件与技术/73-前端与客户端架构/73.7-浏览器渲染流水线与性能预算.md) 的配套 fixture。

| 路径 | 是什么 | 支撑哪一节 |
|---|---|---|
| `bench/probe.js` | 用 CDP 抓首屏请求与体积的探针（`T73_CHROME` 指 chrome 路径，`T73_WAIT` 调等待，`T73_RPC_TIMEOUT` 调超时） | 73.1 |
| `s731/site/` | CSR / SSR 两个测试页面 + 微前端与样式隔离的最小页面 | 73.1 |
| `s731/principle/` | 原理版：不用框架的 `server.js`（CSR vs SSR）与 `stream.js`（流式 SSR） | 73.1 |
| `s731/next-app/` | 生产版：Next.js 14.2.3 四路由（SSG / ISR / SSR / CSR） | 73.1 |
| `s731/raw/c/` | 2026-11-21 抓取的 nextjs.org / linear.app 首页快照 + 汇总 | 73.1 |
| `s731/raw/c-next/` | 2026-11-21 在 macOS 上那一次构建与响应头的原始输出（历史记录） | 73.1 |
| `s731/raw/c-next-docker/` | 2026-12-18 在 Linux 容器里重建的 `build.txt`、`run.txt`、`fail.txt`、`deploy.txt`，正文的数字与报错出自这里 | 73.1 |
| `s731/pwa/` | PWA 离线壳：`site/`（入口 `index.html`、`sw.js`、`manifest.webmanifest`、带哈希资源 `assets/app.28b390f0.js`）、`server.js`、`tests/pwa-test.js`、`raw/`（`00-env.txt`、`01-pwa.txt`） | 73.1（PWA、Service Worker 与离线策略） |
| `s731/security/` | 前端安全基线页面（无 CSP / CSP / nonce / SRI 好与坏 / Cookie / postMessage 跨源）、`tests/security-test.js`、`raw/`（`00-env.txt`、`01-security.txt`） | 73.1（前端安全基线） |
| `s731/design/` | 设计令牌 `tokens.json`（21 个 CSS 变量、6 对对比度）与 3 个含漂移的反/正例组件 CSS、`tools/tokens.mjs`、`out/`、`raw/`（`00-env.txt`、`01-tokens.txt`） | 73.1（设计系统与组件库治理） |
| `s732/raw/` | 2026-12-18 远程 Ubuntu Docker 的原始输出：Go 原理版 outbox、Node 24 / SQLite 3.54.1 生产版（基准 / 重启 / 四条失败路径 / 回退）、分层门禁、Chromium 124 的 JS 与网络实验 | 73.2 |
| `s735/principle/switch.js` | 原理版：只依赖 Node 内置 `crypto` 的状态机（发布 v1/v2 → 旧标签页 → 删旧资源） | 73.5 |
| `s735/site/` | 固定内容的站点 fixture：v1/v2 入口、哈希资源 `app.28b390f0.js` / `app.dfad9627.js`、旧标签页兜底页、`version.json`、`sw.js` | 73.5 |
| `s735/nginx/` | 生产版 `nginx-good.conf` + 失败路径 `nginx-buggy.conf` / `nginx-spa.conf` + 入口策略对照 `nginx-cachetest.conf` | 73.5 |
| `s735/tests/` | CDP 客户端与 4 个复验脚本：缓存头、旧标签页恢复、404 负缓存、分桶粘性 | 73.5 |
| `s735/raw/` | 2026-12-18 远程 Ubuntu Docker（nginx 1.27.4 / Chromium 131）的原始输出：`env` / `nginx` / `cache` / `oldtab` / `negative-cache` / `bucket` / `principle` | 73.5 |
| `s735/gate/` | 前端质量门禁：`src/`（`app.js`、`checkout.js`）、`tests/`（故意留 1 挂）、`budget.json`（gzip 预算 + 禁用 `console.log`）、`tools/gate.mjs`、`raw/`（`00-env.txt`、`01-gate.txt`、`02-app-only.txt`）；`run.sh` 预期 `exit 1` | 73.5（前端测试与质量门禁） |
| `s736/site/` | AI Slop 与加约束后的对照页 + 两条失败路径页面 | 73.6 |
| `s736/principle/` | 原理版：零依赖正则检查器 `slop-lint.mjs` | 73.6 |
| `s736/production/` | 生产版：Playwright 1.49.1 + axe-core 4.10.2 验收门禁 `gate.mjs` | 73.6 |
| `s736/raw/` | 2026-12-18 远程 Linux 容器里原理版 / 生产版 / 失败路径 / 回滚的真实输出 | 73.6 |
| `s737/principle/` | 原理版：Node 内置 `http` 服务器 `server.js` + CDP 探针 `probe.js`（CSS 阻塞、sync/defer/async、布局次数） | 73.7 |
| `s737/production/` | 生产版：nginx 1.27.4 压缩 + 缓存头配置、两份失败路径配置、`verify.sh` 与固定字节的 `site/` | 73.7 |
| `s737/raw/` | 2026-12-18 的探针输出（macOS Chrome 159 / Linux 容器 Chromium 156）与 nginx 实测输出、回退演练 | 73.7 |

跑探针：

```bash
node tools/examples/73-frontend/bench/probe.js tools/examples/73-frontend/s731/site /csr.html /ssr.html
# Linux / 容器里要先指 chrome：T73_CHROME=/path/to/chrome node .../probe.js ...
```

跑原理版（只用 Node 内置模块，不装依赖）：

```bash
node tools/examples/73-frontend/s731/principle/server.js   # 127.0.0.1:3000/csr 与 /ssr
node tools/examples/73-frontend/s731/principle/stream.js   # 127.0.0.1:3001 流式输出
```

跑生产版（要联网装依赖）：

```bash
cd tools/examples/73-frontend/s731/next-app && npm i && npx next build && npx next start -p 3123
```

抓取快照是**静态数据**（2026-11-21），用于复算正文里的 script 数与字节数，不保证线上仍一致；需要最新数据时用 `probe.js` 重抓。

跑 73.7 的原理版与生产版：

```bash
node tools/examples/73-frontend/s737/principle/server.js        # 127.0.0.1:3100
node tools/examples/73-frontend/s737/principle/probe.js          # 另开终端；Linux 容器用 T737_CHROME=/usr/bin/chromium
cd tools/examples/73-frontend/s737/production && PORT=18080 bash verify.sh nginx.conf
```

细节与原始输出见 [s737/README.md](s737/README.md)。

跑 73.5 的原理版与生产版：

```bash
node tools/examples/73-frontend/s735/principle/switch.js          # 原理版，不装依赖
# 生产版：nginx:1.27.4 容器 + 浏览器脚本，见 s735/README.md 的 docker run 块
```

细节与原始输出见 [s735/README.md](s735/README.md)。

跑 73.2 的原理版、生产版与实测：

```bash
cd tools/examples/73-frontend/s732/principle && docker run --rm -v "$PWD:/w" -w /w golang:1.27.1-bookworm go run .
sh tools/examples/73-frontend/s732/layering/gate.sh tools/examples/73-frontend/s732/layering/app/src/main/kotlin/com/example/shop
# 生产版 outbox（Node 24 容器）与 Chromium 124 实验见 s732/README.md 的 docker run 块
```

细节与原始输出见 [s732/README.md](s732/README.md)。
跑 73.1 增补的三组（PWA / 安全基线 / 设计令牌）：

```bash
cd tools/examples/73-frontend/s731/pwa && ./run.sh        # 要本机 Chrome：T73_CHROME=/path/to/chrome
cd tools/examples/73-frontend/s731/security && ./run.sh   # 要本机 Chrome
cd tools/examples/73-frontend/s731/design && ./run.sh     # 只用 Node，不装依赖
```

细节与原始输出分别见 [s731/pwa/README.md](s731/pwa/README.md)、[s731/security/README.md](s731/security/README.md)、[s731/design/README.md](s731/design/README.md)。

跑 73.5 增补的质量门禁（故意留了坏提交，退出码 1 是预期）：

```bash
cd tools/examples/73-frontend/s735/gate && ./run.sh
```

细节与原始输出见 [s735/gate/README.md](s735/gate/README.md)。
