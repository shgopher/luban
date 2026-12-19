# 47.9 Nginx proxy_cache 示例

对应 [47.9 Nginx 代理缓存 proxy_cache](../../../v2/L4-组件与技术/47-网关与入口/47.9-Nginx代理缓存.md)。

- `backend.conf` / `cache.conf`：后端 Nginx 与缓存层 Nginx（`nginx:1.27-alpine`）配置；`slow` 是约 190KB 的限速响应文件。
- `setup.sh`：在 Docker 网络 `cache47` 启动 `backend47`、`nginx47`（宿主机 8080）。
- `run.sh` → `raw.txt`：真实输出：MISS/HIT、query 区分 key、X-Bypass、Cache-Control no-store 不缓存、Authorization 默认缓存导致匿名泄露、`proxy_cache_bypass`+`proxy_no_cache` 修复、8 并发 `/slow` 仅 1 次回源（1 MISS + 7 HIT）、后端停止后过期缓存返回 STALE。
- `teardown.sh`：清理容器与网络。

边界：单机 Nginx；未测第三方 purge 模块、Nginx Plus、HTTPS、多副本缓存。
