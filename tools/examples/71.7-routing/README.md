# 71.7-routing：路径规划与导航

[71.7 路径规划与导航](../../../v2/L4-组件与技术/71-地理位置服务/71.7-路径规划与导航.md) 的配套代码与原始输出。

## 原理版（Go，只用标准库）

```bash
cd tools/examples/71.7-routing/principle
go run .        # 9 路口 12 路段：最快 152.6s、禁行后 157.6s、最短距离 1603.8m、封路改道 217.4s、无路径
```

代码在 `principle/main.go`：状态为 `(路口, 驶入边)` 的 Dijkstra（handles 单行与转弯禁行）、按时间/距离两种代价、封路避让、方位角算转向导航指令。原始回显见 `raw/01-principle.txt`（`golang:1.27.1-bookworm`，`--network none`）。

## 生产版（PostgreSQL 16）

```bash
cd tools/examples/71.7-routing/prod
./run.sh        # 起 postgres:16-alpine → 灌 prod.sql → 打印真实输出 → 删容器
```

`prod.sql` 包含：路口表、路段表（含单行、限速、长度）、转弯禁行表、封路表；`route()` 用递归 CTE 实现带状态的 Dijkstra，`route_steps()` 用方位角生成「直行 / 左转 / 右转」导航指令。实测：默认 157.6s（禁行）、忽略禁行 152.6s、按距离 1603.8m、封路改道 217.4s、全部封死返回 0 行、解除封路后恢复。原始回显见 `raw/02-prod.txt`（PostgreSQL 16.16）。

## raw/

| 文件 | 内容 |
|---|---|
| `raw/01-principle.txt` | 原理版完整输出（路网、6 组路线、导航指令） |
| `raw/02-prod.txt` | 生产版 PostgreSQL 16.16 完整 `psql` 输出 |