# s737：浏览器渲染流水线与性能预算的 fixture

[73.7 浏览器渲染流水线与性能预算](../../../v2/L4-组件与技术/73-前端与客户端架构/73.7-浏览器渲染流水线与性能预算.md) 的配套示例。

| 路径 | 是什么 | 支撑哪一节 |
|---|---|---|
| `principle/server.js` | 原理版：只用 Node 内置 `http` 的服务器，`?ms=800` 把慢资源固定成 800 ms | 原理版、实测 A–D |
| `principle/probe.js` | 自包含探针：拉起 headless Chromium，经 CDP 读导航计时与 `LayoutCount` | 原理版、实测 A–D |
| `production/nginx.conf` | 生产版：nginx 1.27.4 的压缩 + 缓存头配置 | 生产版 |
| `production/nginx.bad-gzip.conf` | 失败路径 A：少写 `gzip_types`，JS/CSS 裸传 | 两条真会踩的失败路径 |
| `production/nginx.bad-cache.conf` | 失败路径 B：入口 HTML 长缓存、带哈希静态资源 no-cache | 两条真会踩的失败路径 |
| `production/verify.sh` | 一条命令起 nginx 容器并按配置量响应头与字节 | 生产版·可验 |
| `production/make-site.js` | 生成固定字节的 `site/`（282,990 B JS / 22,106 B CSS / 1,286 B HTML） | 生产版 |
| `Dockerfile` | 远程验证镜像：Node 22 + Debian 12 的 Chromium 156 | 跨机复现 |
| `raw/` | 本节正文全部数字的原始输出 | 全文 |

## 跑原理版（不装依赖）

需要 Node 22+ 与本机 Chrome/Chromium；Linux 容器里用 `T737_CHROME` 指路径。

```bash
node tools/examples/73-frontend/s737/principle/server.js          # 127.0.0.1:3100
node tools/examples/73-frontend/s737/principle/probe.js            # 另开一个终端
# 容器里：
T737_CHROME=/usr/bin/chromium node tools/examples/73-frontend/s737/principle/probe.js
```

原始输出：[raw/principle-macos-chrome159.json](raw/principle-macos-chrome159.json)（macOS arm64 / Chrome 159.0.8154.59 / Node 22.23.2，4 次中位数）、[raw/principle-linux-chromium156.json](raw/principle-linux-chromium156.json)（远程 Ubuntu 宿主机的 Debian 12 容器 / Chromium 156.0.8078.149；宿主机 load 20+，只取次数，毫秒不作基线）。

## 跑生产版（要 Docker + nginx:1.27.4）

```bash
cd tools/examples/73-frontend/s737/production
PORT=18080 bash verify.sh nginx.conf                 # 压缩与缓存头都对
PORT=18080 bash verify.sh nginx.bad-gzip.conf        # 失败路径 A
PORT=18080 bash verify.sh nginx.bad-cache.conf       # 失败路径 B
```

原始输出：[raw/nginx-good.txt](raw/nginx-good.txt)、[raw/nginx-bad-gzip.txt](raw/nginx-bad-gzip.txt)、[raw/nginx-bad-cache.txt](raw/nginx-bad-cache.txt)、[raw/rollback.txt](raw/rollback.txt)。

## 哪些数会漂、哪些不会

- **不会漂**：布局次数（`left` 60 次、`transform` 1 次；读写交错 100 次 vs 1 次）、响应头字段、原始字节与压缩后字节。
- **会漂**：毫秒数受机器与负载影响。共享宿主机 load 20+ 时，同一组页面的 `/fast` 也会被测出 2,500 ms，所以毫秒只在同一台机器同一轮里对比。
- 生产版验证完 `verify.sh` 会 `docker rm -f s737-nginx`；手动起过容器的话记得删掉。