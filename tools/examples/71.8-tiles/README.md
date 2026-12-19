# 71.8-tiles：地图瓦片与渲染

[71.8 地图瓦片与渲染](../../../v2/L4-组件与技术/71-地理位置服务/71.8-地图瓦片与渲染.md) 的配套代码与原始输出。

## 原理版（Go，只用标准库）

```bash
cd tools/examples/71.8-tiles/principle
go run .        # 北京 (116.4811,39.9968) z10-z15 瓦片编号/分辨率、离线包估算、矢量瓦片精度、边界校验
```

代码在 `principle/main.go`：Web 墨卡托 `lon/lat → z/x/y`、瓦片 bbox 反查、quadkey、离线包瓦片数与体积估算、`extent=4096` 矢量瓦片坐标精度、极地与日期变更线边界处理。原始回显见 `raw/01-principle.txt`（`golang:1.27.1-bookworm`，`--network none`）。关键数字：`z=12` → `x=3373, y=1550`，分辨率 29.28 米/像素；北京城区 `z12–z16` 共 15350 张瓦片，栅格约 209.9MB / 矢量约 134.9MB。

## 生产版（nginx 1.26 反向代理缓存 + Go 瓦片源站）

```bash
cd tools/examples/71.8-tiles/prod
./verify.sh     # 起 Go 源站 + nginx:1.26-alpine → 验 MISS/HIT/304/并发/宕机/恢复/BYPASS/404 → 清理
```

- `main.go`：Go 瓦片源站，`/tiles/{z}/{x}/{y}.png` 生成 256×256 瓦片，`.json` 返回简化矢量瓦片；校验 `z/x/y`；带 `ETag`、`Cache-Control`、`X-Map-Approval-No`（示例审图号，仅演示），支持 `If-None-Match → 304`；`/stats` 记录源站回源次数。
- `nginx.conf`：`proxy_cache` + `proxy_cache_lock on`（防击穿）+ `proxy_cache_use_stale`（源站宕机兜底）+ `?nocache=1` 绕过缓存（`BYPASS` 退路），响应头输出 `X-Cache-Status`。
- 实测：首次 `MISS`（1514 字节 PNG）→ 二次 `HIT`（源站只回源 1 次）→ `If-None-Match` 返回 `304` → 10 并发新瓦片只多回源 1 次 → 停源站后已缓存瓦片仍 `200 HIT`、未缓存返回 `504` → 恢复后 `MISS`/`HIT` → `?nocache=1` 得 `BYPASS` → 越界坐标 `404`。原始回显见 `raw/02-prod.txt`（Go 1.27.1 / nginx 1.26.3）。

## raw/

| 文件 | 内容 |
|---|---|
| `raw/01-principle.txt` | 原理版完整输出（瓦片金字塔表、离线包估算、矢量瓦片精度、边界用例） |
| `raw/02-prod.txt` | 生产版完整 curl 回显（缓存 MISS/HIT/304/并发/宕机/恢复/BYPASS/404） |