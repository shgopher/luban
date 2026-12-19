# 74.1 生产版：nginx 1.27.4 + Go 竞价服务 + Redis 8.10.2

对应正文 [74.1 广告系统全景](../../../../../v2/L4-组件与技术/74-广告与营销架构/74.1-广告系统全景.md) 的「生产版」一节。两个机制：同步链路的网关超时降级、异步计费的幂等去重与预算原子扣减。

## 目录

| 文件 | 作用 |
|---|---|
| `adserver/main.go` | Go 竞价服务：`/bid` 按 eCPM 选赢家，`/event` 做幂等去重与 Lua 原子扣预算；只依赖标准库 |
| `adserver/candidates.json` | 两条计划的出价与 pCTR/pCVR 配置 |
| `adserver/Dockerfile` | 多阶段构建：`golang:1.27.1-bookworm` 编译，`alpine:3.20` 运行 |
| `nginx.conf` | 网关：80ms 上游超时、502/503/504 转 `@fallback` 兜底广告、`X-Ad-Source` 标记来源 |

## 跑法（远程 Ubuntu，Docker 29.10.2）

```bash
cd tools/examples/74-ad-models/74.1/production
docker network create l741x-net
docker run -d --name l741x-redis --network l741x-net --network-alias redis redis:8.10.2
docker exec l741x-redis redis-cli MSET budget:camp_cpa 60 budget:camp_cpc 100
docker build -t l741x-adserver:v1 ./adserver
docker run -d --name l741x-adserver --network l741x-net --network-alias adserver -e SLOW_MS=0 l741x-adserver:v1
docker run -d --name l741x-nginx --network l741x-net -p 127.0.0.1:18081:8080 \
  -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" nginx:1.27.4
```

注意：nginx 在启动时解析一次 `adserver` 的地址；重建竞价服务容器后要 `docker restart l741x-nginx` 让它重新解析。

## 验证过的路径

- 正常：`camp_cpa` eCPM 15 胜出 → `impression` 返回 `not_billable` → `conversion` `evt-1` 扣 30（余额 60→30）→ 重复 `evt-1` 返回 `duplicate_event` 不重复扣 → `evt-2` 扣到 0 → 再竞价轮到 `camp_cpc`（eCPM 12）→ `click` 扣 0.6（余额 99.4）。
- 超时：`SLOW_MS=200` 超过 nginx 80ms 超时 → 网关返回 200 兜底 `{"ad":"house_promo","source":"fallback"}`，`X-Ad-Source: fallback`，日志有 `upstream timed out`。
- Redis 挂：`/bid` 仍返回兜底 200，`/event` 返回 503 `{"error":"redis_unavailable"}`。
- 无候选：预算全 0 时竞价服务返回 503 `no_bid`，网关转兜底 200。

完整真实输出见 [raw-74.1-production.txt](../raw-74.1-production.txt)，清理回显见 [raw-74.1-cleanup.txt](../raw-74.1-cleanup.txt)。