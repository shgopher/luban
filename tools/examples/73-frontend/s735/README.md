# s735：前端发布与灰度的 fixture

[73.5 前端发布与灰度](../../../v2/L4-组件与技术/73-前端与客户端架构/73.5-前端发布与灰度.md) 的配套示例。全部数字来自 2026-12-18 在远程 Ubuntu 24.04.1 上的 Docker 复验（Docker 29.10.2 / `nginx:1.27.4` / `mcr.microsoft.com/playwright:v1.49.1-jammy` 里的 Node v22.12.0 与 Chromium 131.0.6778.33），原始输出在 `raw/`。

| 路径 | 是什么 | 支撑哪一节 |
|---|---|---|
| `principle/switch.js` | 原理版：只依赖 Node 内置 `crypto` 的状态机，演「发布 v1 → 发布 v2 → 旧标签页 → 删旧资源」四步 | 原理版 |
| `site/v1/`、`site/v2/` | 两份固定内容的站点 fixture：`index.html` 163 B，哈希资源 `app.28b390f0.js`（v1）与 `app.dfad9627.js`（v2） | 缓存策略矩阵、生产版 |
| `site/v1/oldtab-recover.html` | 旧标签页：chunk 404 自动刷新一次（`sessionStorage` 计数上限 1） | 生产版·失败路径 3 |
| `site/version.json`、`site/sw.js` | 版本小文件与 SW 脚本，用来验 `no-store` 与 `no-cache` | 生产版·可验 |
| `nginx/nginx-good.conf` | 生产版：四个 `location` + `map $status`，端口 18701 | 生产版·可抄 |
| `nginx/nginx-buggy.conf` | 失败路径 1：`/assets/` 恒发 `immutable`，404 也带上，端口 18703 | 生产版·失败路径 1 |
| `nginx/nginx-spa.conf` | 失败路径 2：SPA 全量兜底 `try_files $uri /index.html`，端口 18702 | 生产版·失败路径 2 |
| `nginx/nginx-cachetest.conf` | 入口策略对照：18711 `no-store`，18712 `max-age=300`，带 `s735` 格式日志 | 缓存策略矩阵实测、生产版·可退 |
| `tests/cdp.js` | 自包含 CDP 客户端（拉起 Chromium，走 `--remote-debugging-port`） | 生产版各实测 |
| `tests/cache-test.js` | 两种入口策略下 5 种导航的 `transferSize` / `deliveryType` / 回源次数 | 缓存策略矩阵实测、可退 |
| `tests/oldtab-test.js` | 旧标签页请求已删 chunk → 404 → 自动刷新 → 同会话第二次不再刷新 | 生产版·失败路径 3 |
| `tests/negative-cache-test.js` | 404 带 immutable 时的负缓存：补回资源后仍 `fromDiskCache:true` | 生产版·失败路径 1 |
| `tests/bucket.js` | 1000 新用户分桶、同一 uid 1000 次哈希 vs 随机模式的粘性 | 灰度键与批次 |
| `raw/` | 本节正文全部数字的原始输出：`env.txt`、`nginx.txt`、`cache.txt`、`oldtab.txt`、`negative-cache.txt`、`bucket.txt`、`principle.txt` | 全文 |

## 跑原理版（不装依赖）

```bash
node tools/examples/73-frontend/s735/principle/switch.js
```

## 跑生产版（要 Docker + nginx:1.27.4）

容器统一 `--network host`，把 `site/v1/` 与 `site/v2/` 里的文件放进同一棵 `/srv/www`（`index.html` 取 v1 或 v2 的入口，两个哈希资源都在），再挂配置：

```bash
cd tools/examples/73-frontend/s735
docker run -d --name l735-good --network host \
  -v "$PWD/nginx/nginx-good.conf:/etc/nginx/nginx.conf:ro" \
  -v "$PWD/site:/srv/www:ro" nginx:1.27.4
curl -sI http://127.0.0.1:18701/ | grep -i cache-control      # no-store
docker rm -f l735-good
```

浏览器侧用 Playwright 镜像（chromium 在 `/ms-playwright/chromium-1148/chrome-linux/chrome`）：

```bash
docker run --rm --network host -v "$PWD/tests:/work/tests" -v "$PWD/raw:/work/raw" \
  -e CHROME=/ms-playwright/chromium-1148/chrome-linux/chrome \
  mcr.microsoft.com/playwright:v1.49.1-jammy node /work/tests/cache-test.js
```

`tests/*.js` 的站点根默认取 `path.resolve(__dirname, '..')`，需要在容器里把 `site/`、`nginx/` 与 `tests/` 放进同一目录（如 `/work`），与上面 `-v "$PWD/tests:/work/tests"` 对齐时再挂 `site` 与 `nginx`。验完执行 `docker rm -f l735-good l735-spa l735-buggy l735-cachetest` 并删掉临时目录。

## 哪些数不会漂、哪些会漂

- **不会漂**：响应头字段、状态码、`Content-Length`（163 / 74 / 153 B）、内容哈希（`28b390f0` / `dfad9627`）、分桶结果（511/489、`c2303048` → 桶 92）。
- **会漂**：`transferSize` 受 Chromium 版本与连接复用影响（本节记 463 B / 0 B），`deliveryType` 取决于该版本 DevTools 协议是否上报；换浏览器版本应重新跑 `cache-test.js`。
- 远程复验完成后容器与 `/root/luban735` 已清理，镜像（nginx、node、playwright）为共享镜像未删。