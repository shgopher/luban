# s731/pwa：PWA 与 Service Worker 的实测 fixture

[73.1 前端架构](../../../../../v2/L4-组件与技术/73-前端与客户端架构/73.1-前端架构.md) 增补节「PWA、Service Worker 与离线策略」的配套示例。

| 路径 | 是什么 | 支撑哪一节 |
|---|---|---|
| `site/index.html`、`site/assets/app.28b390f0.js`、`site/manifest.webmanifest` | 最小离线壳：注册 SW、调 `/api/data`、带哈希的静态脚本 | 实测 1–4 |
| `site/sw.js` | Service Worker：`/assets/` cache-first、`/api/` network-first（断网回缓存并标 `from=sw-cache`）、导航 network-first 回退 `/index.html`；`install` 预缓存、`activate` 清旧缓存并 `clients.claim()` | 实测 1–4 |
| `server.js` | 站点服务器：静态文件、会变版本的 `/api/data`、`/__stats` 命中计数、`stop()/listen()` 模拟断网和恢复 | 实测 2–3 |
| `tests/pwa-test.js` | 用 `../s735/tests/cdp.js` 拉本机 Chrome 跑：首次加载 → 二次访问 → 停服务器重载 → 恢复后重载（比 cache-first / network-first）→ 发 v2 新 SW | 实测 1–4 |
| `raw/00-env.txt` | 运行环境：node v22.23.2 / Darwin 24.6.0 arm64 / Google Chrome 159.0.8154.59 | 全文 |
| `raw/01-pwa.txt` | 最近一次真实回显 | 全文 |

## 跑法

```bash
cd tools/examples/73-frontend/s731/pwa
./run.sh     # 可用 T73_CHROME 指定别的 Chrome 路径
```

## 实测结论（2026-12-19，本机 macOS arm64 / Chrome 159.0.8154.59）

- 首次加载：SW `activated`，`caches = v1`，预缓存 `index.html` 与 `/assets/app.28b390f0.js`；`/api/data` 首次由网络返回（那时页面还没被 SW 接管）。
- 第二次访问：`controller = yes`，`/api/data` 进入 SW 缓存。
- 停掉服务器再重载：页面照常出（`luban 离线壳 V1`），接口来自 SW 缓存（`version=1 from=sw-cache`）。
- 恢复网络、服务端版本升到 2：本次重载 `/index.html +1`、`/assets/app.28b390f0.js +0`、`/api/data +1`；带哈希脚本在预缓存之后不再回源（累计 2）。
- 发布基于 v2 的新 SW：两次加载后 `caches` 只剩 `v2`，新标题 `luban 离线壳 V2`，`controller` 存在。
