# 71.4-mapmatch：地图匹配与轨迹纠偏（71.4 增补配套）

[71.4 轨迹存储与查询](../../../v2/L4-组件与技术/71-地理位置服务/71.4-轨迹存储与查询.md) 增补小节「地图匹配与轨迹纠偏」的配套代码与原始输出。

## 原理版（Go，只用标准库）

```bash
cd tools/examples/71.4-mapmatch/principle
go run .      # 跳点剔除、逐点最近投影、Viterbi 匹配、停留识别
```

代码在 `principle/main.go`：3×3 路网（12 条路段）+ 31 点合成轨迹（移动 18 + 静止 13）。实测：速度尖峰剔除 1 个跳点（seq 12）；逐点最近正确 15/16（被 300 m 北漂带偏到 h2m）；Viterbi 16/16 还原 `h1w → h1m → v3b → v3m`；停留识别（R=30m、60s）识别出 120s 停留（覆盖 13 点），静止段抖动累加 160m 归零。原始回显见 `raw/01-principle.txt`（`golang:1.27.1-bookworm`，`--network none`）。

## 生产版（PostgreSQL 16.16）

```bash
cd tools/examples/71.4-mapmatch/prod
./run.sh      # 起 postgres:16-alpine → 建表/函数/31 点 → 跑匹配与回滚 → 删容器
```

- `prod.sql`：`road_edge`、`track_raw`（内嵌 31 点）、`spikes`（速度尖峰）、`matched_naive`（逐点最近投影）、`run_viterbi()`（PL/pgSQL DP：候选最近 3 条，邻接切换 80m / 非邻接 1500m）、`viterbi_result`、`detect_stay(uid, r_m, min_s)`、`match_param` 参数表。
- 实测：跳点 `seq=12`；逐点最近 15/16（avg offset 26.7m，seq 8 错到 h2m 237.7m）；Viterbi 16/16，道路序列 `h1w → h1m → v3b → v3m`；停留 start_ts=1170 end_ts=1300 dur=130s（第 17 点已到终点，共 14 点）；原始移动累加 3886.4m（含跳点），静止抖动 160.0m；切换惩罚调 0 后 Viterbi 退化为 15/16，恢复参数后回到 16/16。原始回显见 `raw/02-prod.txt`。

## raw/

| 文件 | 内容 |
|---|---|
| `raw/01-principle.txt` | 原理版完整输出（跳点、最近投影、Viterbi、停留） |
| `raw/02-prod.txt` | 生产版 PostgreSQL 16.16 完整回显（含参数回滚） |