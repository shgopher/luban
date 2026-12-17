# 59.6-metrics-platform：度量体系与数据平台（口径复算与 Superset 6.1.0）

对应节：[59.6 度量体系与数据平台](../../../v2/L5-工程效能/59-研发效能度量/59.6-度量体系与数据平台.md)。

两件交付物都在：原理版回答「同一批测试事件，为什么卡片口径 3.5 天、任务口径 1.0 天，差的 2.5 天去哪了」；生产版回答「用真实开源平台 Superset 6.1.0 接真实数据库、建库表图并取数，怎么验、怎么退」。

## 跑法

环境：原理版在远程 Ubuntu 24.04.1 LTS + Docker 29.10.2 的 `golang:1.27.1-bookworm`（Go 1.27.1）实跑，并在本地 Docker 29.9.2 同镜像复跑，两处输出逐字一致。生产版因远程验证机当时被其它任务压到 load 23、docker 命令超时，回退到本地 macOS + Docker 29.9.2，镜像 `apache/superset@sha256:16b50bbe…`（Superset 6.1.0）与 `postgres:16-alpine`。

```bash
# 原理版：一张确定的测试排期 → 卡片口径 vs 任务口径
docker run --rm -v "$PWD/principle":/work -w /work golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'

# 生产版：起 Postgres 与 Superset 6.1.0，建库表图并取数（端口 18088）
docker network create luban596-net
docker run -d --name luban596-pg --network luban596-net --memory 300m \
  -e POSTGRES_USER=superset -e POSTGRES_PASSWORD=superset -e POSTGRES_DB=superset \
  postgres:16-alpine
# 等 pg_isready 后灌 7 行样例数据
docker exec luban596-pg psql -U superset -d postgres -c 'CREATE DATABASE analytics;'
docker exec -i luban596-pg psql -U superset -d analytics < production/dora_metrics.sql

docker run -d --name luban596-superset --network luban596-net --memory 700m \
  -p 18088:8088 -e SUPERSET_SECRET_KEY=luban596-demo-secret \
  -v "$PWD/production/superset_config.py:/app/pythonpath/superset_config.py:ro" \
  apache/superset@sha256:16b50bbef6648912a79e3293d418fefa743ce555d36c5af6b85d859119ed7f88 sleep infinity

docker exec --user root luban596-superset uv pip install psycopg2-binary
docker exec --user root luban596-superset superset db upgrade
docker exec --user root luban596-superset superset fab create-admin \
  --username admin --firstname Admin --lastname User --email admin@example.com --password admin
docker exec --user root luban596-superset superset init
docker exec -d --user root luban596-superset sh -c \
  'superset run -h 0.0.0.0 -p 8088 --with-threads > /tmp/superset-run.log 2>&1'

# 走 API：登录 → CSRF → 建库 → 建数据集 → 建图 → 真实取数
bash production/api_demo.sh http://127.0.0.1:18088

# 清理
docker rm -f luban596-superset luban596-pg
docker network rm luban596-net
```

## 真实输出

完整回显见 `raw/00-principle-remote.txt`、`raw/00-principle-local.txt`、`raw/02-fail-no-driver-local.txt`、`raw/03-init-local.txt`、`raw/04-api-local.txt`、`raw/05-failures-stats-local.txt`、`raw/06-version-local.txt`、`raw/07-cleanup-local.txt`。关键几行：

```text
# 原理版 principle/main.go（远程与本地逐字一致）
口径 A（需求卡片 待测试 → 待发布）：均值 3.5 天（P50 3.5）
口径 B（单个测试任务执行时长）    ：均值 1.0 天
两口径差 2.5 天；卡片口径里 71% 的时间在排队，没人在测
同一份数据、同一周，两个平台各报一个数 —— 谁都没说谎

# 生产版：Superset 6.1.0 初始化
superset db upgrade      14.86 s
fab create-admin          5.02 s   Admin User admin created.
superset init             6.60 s
/health 200 OK（启动后 4 s），/login/ 200

# API 链路
login 200 token_len=324；csrf 200 csrf_len=91
POST /api/v1/database/ -> 201 id=1
POST /api/v1/dataset/  -> 201 id=1（public.dora_metrics，3 列）
POST /api/v1/chart/    -> 201 id=1
POST /api/v1/chart/data -> 200 rowcount=7，sum(deploys)=26，avg(lead_time_hours)=21.17

# 资源峰值
superset memory.peak=323940352（≈308.9 MiB / 700 MiB）
postgres memory.peak=194695168（≈185.7 MiB / 300 MiB）
```

## 失败路径

```text
# A 6.1.0 镜像默认不带 Postgres 驱动
superset version -> ModuleNotFoundError: No module named 'psycopg2'
# 补法：uv pip install psycopg2-binary；报 Permission denied 时 docker exec 加 --user root

# B 写 API 只带 Bearer、不带 CSRF
POST /api/v1/database/ -> 400 {"message": "400 Bad Request: The CSRF token is missing."}
# 补法：GET /api/v1/security/csrf_token/（带 cookie jar）后带 X-CSRFToken

# C 数据集表名写错
POST /api/v1/dataset/ table_name=no_such_table -> 422
{"message":{"table":["Table [analytics.public.no_such_table] could not be found, ..."]}}
```

## 浮动说明

- 原理版的 4 名测试、每需求 4 个任务、每任务 1 天、每周 6 个需求、50 周都是**示例参数**，换成真实数据会得到不同的均值，但“卡片口径（含排队）≥ 任务口径（纯执行）”不变。
- 生产版的 7 行 `dora_metrics` 是示例数据（7 天 26 次部署、平均 21.17 小时），与原理版的测试队列不是同一批数据，不要混着对。
- `superset run` 是 Flask 开发服务器，仅用于验证；生产应使用 gunicorn / 官方 compose 并配置 HTTPS、SSO 与多用户权限。
- 内存峰值随执行的 API 链路与查询量波动；本节读数对应“初始化 + 建库表图 + 一次取数”。