# 60.2 数仓分层：可跑示例（SQLite 原理版 + dbt 1.8.7 / PostgreSQL 16 生产版）

对应正文：[60.2 数仓分层：ODS、DWD、DWS、ADS](../../../v2/L4-组件与技术/60-数据平台与数仓/60.2-数仓分层.md)。

两层用同一组订单数据：前两批是 8 个订单被整批投递两次（第二批把 o2 金额从 200 改成 210），第三批是 10 月 6 日才到的三条记录（o2 退款、o5 退款、o9 新支付）。数字能逐一对上正文。

## 原理版：SQLite 四层

文件：`principle/warehouse_layers.py`，只用 Python 标准库；Go 标准库没有自带 SQLite 引擎，所以这里用 Python 当喂 SQL 的薄壳，正文已写明原因。脚本没有第三方依赖，任何带 Python 3 的系统都能跑。

```bash
python3 principle/warehouse_layers.py
```

真实输出：`raw/run2.log` 第 1 节（远程 Ubuntu 24.04 `python:3.11-slim` 容器内跑），关键数字：

- ODS 16 行；报表直查 ODS（错误示范）数到 12 行、金额 1910.00 元；
- DWD 去重后 8 单；DWS / ADS 10-01、10-02、10-03 分别为 310 / 300 / 350；
- 幂等校验两次哈希同为 `4ef3aa751722/7cb5233faf74`；
- 灌入第三批后 ADS 10-01/02/03/04 = 310/300/350/60 → 100/300/200/60，毛 1020.00 / 净 660.00；ODS 直查涨到 1970.00，虚高 93.1%。

## 生产版：PostgreSQL 16 + dbt-core 1.8.7 / dbt-postgres 1.8.2

目录：`production/`，含 `Dockerfile`、`dbt_project.yml`、`profiles.yml`、`models/{sources.yml,dwd_trade_order_di.sql,dws_trade_sales_1d.sql,ads_trade_gmv_1d.sql,schema.yml}`、`tests/assert_amounts_non_negative.sql`、`seed/seed_batch12.sql`、`seed/seed_batch3.sql`、`run-remote.sh`。

验证环境：远程 Ubuntu 24.04（内核 6.8.0-48-generic）、Docker 29.10.2、PostgreSQL 16.16、镜像内 Python 3.11.18 + dbt-core 1.8.7 + dbt-postgres 1.8.2。完整脚本：

```bash
# 在远程 Linux 机器上，把 production/ 与 principle/ 放到 /tmp/luban602/
bash /tmp/luban602/production/run-remote.sh
```

最小手动复现（对应正文「可抄」）：

```bash
docker network create luban602-net
docker run -d --name luban602-pg --network luban602-net \
  -e POSTGRES_PASSWORD=luban602pass -e POSTGRES_DB=warehouse postgres:16-alpine
docker build -t luban602-dbt:1.8.7 production
docker run --rm --network luban602-net -v "$PWD/production":/dbt -w /dbt \
  -e DBT_PROFILES_DIR=/dbt -e DBT_PGHOST=luban602-pg -e DBT_PGUSER=postgres \
  -e DBT_PGPASSWORD=luban602pass luban602-dbt:1.8.7 dbt run
```

真实输出：`raw/run2.log`（389 行）、`raw/run2-fix.log`（52 行）、清理回显 `raw/cleanup.log`。主脚本覆盖：

1. 首次 `dbt run`：DWD 8 行、DWS 3 行、ADS 3 行；`dbt test` 12 条全 PASS；
2. 幂等重跑：ADS md5 前后都是 `ef27ecfb002b5d9aa74236b64fd64e36`；
3. 失败路径 A：`lookback_from=2026-10-04` 时任务仍 `PASS=3`、`EXIT=0`，但 10-01 净额停在 310.00、10-03 停在 350.00；改回 `2026-10-01` 后恢复 100.00 / 200.00，合计毛 1020.00 / 净 660.00；
4. 失败路径 B：注入 `refund_pending` 后 `dbt test --select dwd_trade_order_di` 报 `FAIL 1`、`EXIT=1`；删掉 ODS 坏行并增量重跑 DWD 后测试仍 FAIL（merge 不传播删除），直到 `dbt run --full-refresh --select dwd_trade_order_di` 后 `dbt test` 6/6 PASS（见 `raw/run2-fix.log`）；
5. 可退：改坏 ADS 10-01 净额为 9999.99 后，`dbt run --full-refresh --select dws_trade_sales_1d ads_trade_gmv_1d` 从 DWD 重建恢复 310.00 / 100.00 / 0.6774。

## 浮动说明与清理边界

- `SELECT ... in 1.34s / 0.36s / 0.89s` 等耗时只属于这次 1 核 1.9 GiB 的远程机，重跑会漂；判据看行数、金额与 PASS/FAIL，不看毫秒数。
- `raw/run2-fix.log` 第 13b 条 `dwd bad rows after ods delete and incremental rerun: 1` 是预期结果，用来说明 DWD 增量合并不会传播物理删除。
- 远程验证只创建了 `luban602-pg` 容器、`luban602-net` 网络、`luban602-dbt:1.8.7` 与 `python:3.11-slim` 镜像及 `/tmp/luban602` 目录；未触碰机器上其他任务容器/镜像/文件。验证后已按此边界清理，清理回显见 `raw/cleanup.log`（清理后 `luban602` 容器/网络/镜像与 `/tmp/luban602` 均无残留）。
- 未验证：Iceberg 快照回退、Spark SQL / Hive SQL 写法、Airflow 调度配置——正文只做选型索引，未给这些产品真实输出。
