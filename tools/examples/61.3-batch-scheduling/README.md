# 61.3 批处理与调度 示例

对应正文：[61.3 批处理与调度](../../../v2/L4-组件与技术/61-大数据处理/61.3-批处理与调度.md)

## 布局

```text
61.3-batch-scheduling/
├── principle/main.go              # 原理版：DAG 关键路径 + 按最长剩余链优先的列表调度（Go 1.27.1）
├── production/                    # 生产版：Apache Airflow 2.10.5 + PostgreSQL 16
│   ├── dags/batch_orders.py       # wait_ods_orders -> dwd_orders -> dws_orders -> ads_orders
│   ├── dags/priority_demo.py      # pool 1 槽位 + priority_weight 1000/100/1
│   ├── scripts/{dwd,dws,ads,rollback}.sh
│   ├── data/ods/orders/2026-12-12..19/
│   └── state/fail_once_2026-12-17
└── raw/
    ├── raw_principle.txt          # 原理版本地 Docker 原始回显
    └── raw_production.txt         # 生产版本地 Docker 原始回显
```

## 原理版（Go 1.27.1，标准库）

```bash
cd principle
GO111MODULE=off go vet main.go
GO111MODULE=off go run main.go
```

本机 macOS 与 Docker 镜像 `golang:1.27.1-bookworm` 都跑过；`gofmt -l .` 无输出，`go vet main.go` 无报错。核心输出（与正文手算一致）：

```text
关键路径长度=20 路径=[1 2 4 5 9 10]
并行度=1  makespan=30 相对关键路径=1.50x
并行度=2  makespan=22 相对关键路径=1.10x
并行度=4  makespan=20 相对关键路径=1.00x
并行度=8  makespan=20 相对关键路径=1.00x
```

`P=4` 时逐槽位时间线与正文手算一致：槽位 1 取数 `0→2`；槽位 2 清洗订单 `2→8`、槽位 3 清洗退款 `2→6`；槽位 4 关联维表 `8→13`；槽位 1–4 四个聚合任务 `13→15`；槽位 1 合并汇总 `15→18`；槽位 2 导出报表 `18→20`。

## 生产版（Airflow 2.10.5 / Python 3.11.18 / PostgreSQL 16.16，Docker）

启动步骤见 [production/README.md](production/README.md)。完整原始回显见 `raw/raw_production.txt`，要点：

- 正常成功：`scheduled__2026-12-16` 全任务 `success`，日志 `DWD_WRITE ds=2026-12-16 rows=5`、`DWS_WRITE ds=2026-12-16 cities=3 total=450`、`ADS_PUBLISH ds=2026-12-16 total=450 current=2026-12-16`。
- 重试成功：`manual__2026-12-17` 的 `dwd_orders` `try_number=2`；第一次 `INJECTED FAILURE ... attempt=1` + `UP_FOR_RETRY`，第二次 `RETRY_OK ... attempt=2` + `DWD_WRITE ds=2026-12-17 rows=3`。
- 失败路径 1：`manual__2026-12-13` 缺 `_SUCCESS`，`wait_ods_orders` 超时 `AirflowSensorTimeout: Sensor has timed out; run duration of 12.311191 seconds exceeds the specified timeout of 10.0.`，下游三个任务 `upstream_failed`。
- 失败路径 2：`manual__2026-12-12` 全 0 金额，`ads_orders` 三次尝试后 `failed`，日志 `ADS_VALIDATE_FAIL ds=2026-12-12 total=0; keep current=2026-12-17`。
- 补数：`airflow dags backfill batch_orders -s 2026-12-14 -e 2026-12-14` → `backfill__2026-12-14` `success`，日志 `ADS_PUBLISH ds=2026-12-14 total=150 current=2026-12-17 history=1`，历史分区不回拨 `current`。
- 优先级：`priority_demo` 唯一槽位下 `hold_slot` 先跑（`19:12:16.961–19:12:29.719`），随后 `high_priority`（`19:12:31.563`）先于 `low_priority`（`19:12:33.971`）启动。
- 回滚：`rollback.sh` 输出 `ROLLBACK OK current=2026-12-16 label=rollback`。

## 浮动说明

- 生产版时间戳为容器 UTC，比北京时间晚 8 小时；任务起止秒数与传感器 `12.311191` 秒会随机器略漂，状态与 `try_number` 是稳定判据。
- 生产版与原理版用的是不同数据：原理版是 10 个任务的抽象 DAG；生产版是 ODS 订单 CSV 的 4 步 DWD→DWS→ADS 管道，不要求两边 makespan 数字相同。
- 示例在本地 Docker（macOS arm64）完成验证后已清理 `luban613-*` 容器、网络与 `/tmp/luban613-work`；远程 Ubuntu 因负载 20–36 不可用，已清理远程试用目录。