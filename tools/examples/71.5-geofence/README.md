# 71.5-geofence：电子围栏与地理围栏

[71.5 电子围栏与地理围栏](../../../v2/L4-组件与技术/71-地理位置服务/71.5-电子围栏与地理围栏.md) 的配套代码与原始输出。

## 原理版（Go，只用标准库）

```bash
cd tools/examples/71.5-geofence/principle
go run .        # 15 个点 × 2 条围栏 → 6 条事件（enter=2 dwell=2 leave=2）
```

代码在 `principle/main.go`：圆（haversine + 滞回缓冲）/ 多边形（射线法）、连续 N 点去抖、停留一次性触发、重复点与迟到点保护。原始回显见 `raw/01-principle.txt`（`golang:1.27.1-bookworm`，`--network none`）。

## 生产版（PostgreSQL 16）

```bash
cd tools/examples/71.5-geofence/prod
./run.sh        # 起 postgres:16-alpine → 灌 prod.sql → 打印真实输出 → 删容器
```

`prod.sql` 包含：7 张表（围栏、点位、水位、状态机、事件、推送 outbox、模式开关）、`in_polygon()` 射线法、`fence_hit()` 带滞回的圆判定、`ingest_pos()` 完整流水线、`deliver_push()` 退避重试；以及三条失败/可退路径：整批回放幂等、推送失败 `60×2^attempts` 秒退避、`shadow` 模式与 `enabled=false` 灰度停用。原始回显见 `raw/02-prod.txt`（PostgreSQL 16.16）。

## raw/

| 文件 | 内容 |
|---|---|
| `raw/01-principle.txt` | 原理版完整输出（逐点处理、事件流水、最终状态、汇总） |
| `raw/02-prod.txt` | 生产版 PostgreSQL 16.16 完整 `psql` 输出（15 点、回放、推送失败重试、shadow、停用围栏） |