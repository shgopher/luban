# 61.3 生产版：Apache Airflow 2.10.5 + PostgreSQL 16

对应正文：[61.3 批处理与调度](../../../v2/L4-组件与技术/61-大数据处理/61.3-批处理与调度.md)

这一层只回答「上生产怎么接」：真实 Airflow 2.10.5、真实 PostgreSQL 16、真实 DAG、真实失败输出和回滚脚本。目录里不放原理版的 Go 代码。

## 布局

```text
production/
├── airflow.env                 # Airflow 环境变量：LocalExecutor、parallelism=4、元数据库指向 luban613-pg
├── dags/
│   ├── batch_orders.py         # 主 DAG：wait_ods_orders -> dwd_orders -> dws_orders -> ads_orders
│   └── priority_demo.py        # 优先级演示：hold_slot 占住唯一槽位，high/low 同时就绪
├── scripts/
│   ├── dwd.sh                  # 清洗：去掉 amount<=0 的行；2026-12-17 注入一次失败
│   ├── dws.sh                  # 按城市聚合金额
│   ├── ads.sh                  # 校验合计>0 才发布，维护 current/prev 两个指针
│   └── rollback.sh             # 把 current 恢复成 prev
├── data/ods/orders/2026-12-12..19/
│   ├── orders.csv              # 每日订单明细
│   └── _SUCCESS                # 分区完成标记；2026-12-13 故意没有
└── state/fail_once_2026-12-17  # 重试注入标记：第一次 dwd 失败，第二次成功
```

`2026-12-12` 的订单金额全为 0，用来触发 ADS 校验失败；`2026-12-13` 缺少 `_SUCCESS`，用来触发传感器超时；`2026-12-17` 有 `fail_once_2026-12-17` 标记，用来触发第一次失败、第二次重试成功；`2026-12-14` 用来演示 `backfill`。

## 环境与启动（macOS arm64 Docker 29.9.2 实跑）

前置：Docker 可用，能拉取 `python:3.11-slim`、`postgres:16-alpine`。

```bash
# 1. 元数据库：PostgreSQL 16
docker network create luban613-net
docker run -d --name luban613-pg --network luban613-net \
  -e POSTGRES_USER=airflow -e POSTGRES_PASSWORD=airflow -e POSTGRES_DB=airflow \
  postgres:16-alpine

# 2. 把 production 复制到工作目录，并在 python:3.11-slim 里建 Linux venv
mkdir -p /tmp/luban613-work/prod
cp -r production/. /tmp/luban613-work/prod/
docker run --rm -v /tmp/luban613-work:/work python:3.11-slim bash -c \
  'python -m venv /work/venv && /work/venv/bin/pip install apache-airflow==2.10.5 psycopg2-binary==2.9.10'

# 3. Airflow 容器：入口 sleep infinity，scheduler 稍后从容器内启动
docker run -d --name luban613-airflow --network luban613-net \
  --env-file /tmp/luban613-work/prod/airflow.env \
  -v /tmp/luban613-work/prod:/work \
  -v /tmp/luban613-work/venv:/work/venv \
  python:3.11-slim sleep infinity

# 4. 建表、文件连接、池（1 个槽位）、启动 scheduler、启用 DAG
docker exec luban613-airflow airflow db migrate
docker exec luban613-airflow airflow connections add fs_default --conn-type fs --conn-host /
docker exec luban613-airflow airflow pools set critical_path 1 "61.3 关键路径槽位"
docker exec -d luban613-airflow bash -c "airflow scheduler > /work/logs/scheduler.log 2>&1"
docker exec luban613-airflow airflow dags unpause batch_orders
docker exec luban613-airflow airflow dags unpause priority_demo
```

> `AIRFLOW__LOGGING__BASE_LOG_FOLDER=/work/logs` 管的是任务日志（`logs/dag_id=.../run_id=.../task_id=.../attempt=N.log`）；scheduler 自己的日志在 `/work/airflow/logs/scheduler/`，不是同一个目录。

## 复现命令

```bash
# 查询运行与任务状态
docker exec luban613-pg psql -U airflow -d airflow -c \
  "select execution_date::date as ds, run_id, run_type, state from dag_run where dag_id='batch_orders' order by execution_date;"
docker exec luban613-pg psql -U airflow -d airflow -c \
  "select task_id, state, try_number from task_instance where dag_id='batch_orders' and run_id='manual__2026-12-17T00:00:00+00:00' order by task_id;"

# 手动触发某一天（-e 给逻辑日期；必须是当前 UTC 时间之前的日期，否则 run 会停在 queued）
docker exec luban613-airflow airflow dags trigger -e 2026-12-17T00:00:00+00:00 batch_orders

# 补数 2026-12-14
docker exec luban613-airflow airflow dags backfill batch_orders -s 2026-12-14 -e 2026-12-14

# 优先级演示
docker exec luban613-airflow airflow dags trigger -e 2026-12-12T00:00:00+00:00 priority_demo
docker exec luban613-pg psql -U airflow -d airflow -c \
  "select task_id, state, priority_weight, start_date, end_date from task_instance where dag_id='priority_demo' order by start_date;"

# 回滚：current 恢复成 prev
docker exec luban613-airflow bash -c "bash /work/scripts/rollback.sh"
```

## 真实结果（原始回显见 `../raw/raw_production.txt`）

- 环境：Airflow **2.10.5**、Python **3.11.18**、PostgreSQL **16.16**。
- **正常成功**：`scheduled__2026-12-16` 四个任务全部 `success`、`try_number=1`；日志依次 `DWD_WRITE ds=2026-12-16 rows=5`、`DWS_WRITE ds=2026-12-16 cities=3 total=450`、`ADS_PUBLISH ds=2026-12-16 total=450 current=2026-12-16`。
- **重试成功**：`manual__2026-12-17` 的 `dwd_orders` 第一次输出 `INJECTED FAILURE ds=2026-12-17 attempt=1` 并 `Marking task as UP_FOR_RETRY`，第二次输出 `RETRY_OK ds=2026-12-17 attempt=2` 与 `DWD_WRITE ds=2026-12-17 rows=3`，`try_number=2`，四个任务最终 `success`。
- **失败路径 1（ODS 缺标记）**：`manual__2026-12-13` 的 `wait_ods_orders` 反复 `Poking for file /work/data/ods/orders/2026-12-13/_SUCCESS`，最终 `airflow.exceptions.AirflowSensorTimeout: Sensor has timed out; run duration of 12.311191 seconds exceeds the specified timeout of 10.0.`；`wait_ods_orders=failed`，下游 `dwd/dws/ads=upstream_failed`，整条 run `failed`。
- **失败路径 2（ADS 校验失败）**：`manual__2026-12-12` 的 `ads_orders` 三次尝试（`try_number=3`）后 `failed`，日志 `ADS_VALIDATE_FAIL ds=2026-12-12 total=0; keep current=2026-12-17`，`current.txt` 没有被坏分区覆盖。
- **补数不回拨指针**：`backfill__2026-12-14` 的 `run_type=backfill`、`state=success`，日志 `ADS_PUBLISH ds=2026-12-14 total=150 current=2026-12-17 history=1`，历史分区只写自己的报告，不把 `current` 倒拨回 12-14。
- **优先级**：`priority_demo` 中 `hold_slot`（`priority_weight=1000`）先占唯一槽位 `19:12:16.961–19:12:29.719`；它结束后权重 100 的 `high_priority` 于 `19:12:31.563` 启动，权重 1 的 `low_priority` 于 `19:12:33.971` 才启动。
- **回滚**：`rollback.sh` 输出 `ROLLBACK OK current=2026-12-16 label=rollback`，回滚后 `current=2026-12-16`。

## 验证中修掉的两个真实问题

1. **同一分区重复发布会把 `prev` 覆盖成自己**：早期 `ads.sh` 无条件把 `current` 抄进 `prev`，12-17 重跑一次后 `prev=2026-12-17`，回滚等于没回滚。改成只有 `current` 不是当前 `ds` 时才写 `prev`，并增加「历史分区只写报告、不回拨 `current`」的分支。
2. **逻辑日期晚于当前 UTC 时间会停在 `queued`**：手动触发 `-e 2026-12-18T00:00:00+00:00` 时（当时 UTC 还是 12-17 19:xx），`dag_run` 一直 `queued`、`task_instance` 全空。这是 Airflow 按逻辑时间判断 run 是否到点，不是 scheduler 挂了；改用已过去的日期（12-13、12-12）后正常调度。

## 清理

验证完成后执行：

```bash
docker rm -f luban613-airflow luban613-pg
docker network rm luban613-net
rm -rf /tmp/luban613-work
```

远程 Ubuntu 服务器 `189.24.91.75` 曾尝试搭建，但主机负载 20–36 导致 Airflow CLI 每次 1–2 分钟、scheduler 反复超时，已清掉远程的 `luban613-*` 容器、网络与 `/root/luban613-20261218`；上述结果是切到本地 Docker 后跑出的。

## 浮动说明

- 时间戳是容器内 UTC 时间，比北京时间晚 8 小时；日志与 `psql` 查询里的 `19:xx` 对应北京时间次日 `03:xx`。
- 任务起止时间、`AirflowSensorTimeout` 的 `12.311191` 秒会随机器与轮询时刻略漂，关键看 `failed / upstream_failed / success` 状态与 `try_number`。
- `2026-12-13` 的传感器在 `timeout=10` 下实际耗时约 12.3 秒，因为 Airflow 在每轮 poke 结束后才检查超时；这是框架行为，不保证精确到 10.0 秒。
- 重新跑前要把工作目录 `data/` 里的 `dwd/`、`dws/`、`ads/` 生成物和 `state/fail_once_2026-12-17.done` 清掉，否则 12-17 不会再失败一次。