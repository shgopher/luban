# 61.5 Hive 与 SQL-on-Hadoop：示例区

对应节：[61.5 Hive 与 SQL-on-Hadoop](../../../v2/L4-组件与技术/61-大数据处理/61.5-Hive与SQL-on-Hadoop.md)

本目录有两套演示，输入数据不同，不要拿它们的数字互相比较绝对值：

- `principle/`：**原理版**。一份 456 行的 Go 程序，自己实现迷你列存格式，实测分区裁剪 / row group 统计裁剪 / 列裁剪 / 小文件。
- `production/`：**生产版**。真的 `apache/hive:3.1.3` 容器 + 5 天 150 行小数据，跑分区表、`EXPLAIN`、`MSCK REPAIR`、`DROP PARTITION`、Hive ACID，保存原始回显。

验证环境：Ubuntu 24.04.1 LTS（x86_64，1 核 1.9 GiB 内存），Docker 29.10.2。

## 原理版：Go 迷你列存表

```bash
cd principle
docker run --rm -v "$PWD:/app" -w /app golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'
```

镜像 `golang:1.27.1-bookworm`，同机运行。真实输出见 `principle/principle-raw.txt`。

浮动说明：

- 字节数、row group 数、行数、比例是确定的（zlib 压缩在固定 Go 版本下稳定）。
- `建表 94.9s` 与所有 `ms` 值会随机器负载波动（这台 1 核机器验证时宿主机负载很高）；文章引用的是 `principle-raw.txt` 这一轮的值。

程序在临时目录建三张表后自动删除，不写仓库数据。

## 生产版：Docker 里的 Hive 3.1.3

镜像：`apache/hive:3.1.3`（`sha256:d102ba29ad07e93c303894896203a80b903c0001d80221f1cb9fea92dcac06e4`，内含 OpenJDK 1.8.0_342、Hive 3.1.3、Hadoop 3.1.0 相关 jar）。

### 1. 起容器

```bash
docker pull apache/hive:3.1.3
docker run -d --name luban615-hive \
  -p 127.0.0.1:10000:10000 -p 127.0.0.1:10002:10002 \
  -e SERVICE_NAME=hiveserver2 -e SERVICE_OPTS='-Xmx640m' \
  apache/hive:3.1.3
```

`10000` 是 HiveServer2 的 JDBC 端口，`10002` 是 HiveServer2 的 Web UI。镜像启动时会先跑自带的 Derby `schematool -initSchema`，日志里出现 `Initialized schema successfully..` 后，再把容器内的 `/opt/hive/bin/beeline` 连上去。小内存机器把堆限制到 `-Xmx640m`。

### 2. 按顺序执行 SQL

把 `sql/*.sql` 拷进容器再执行，例如：

```bash
docker cp sql/step1.sql luban615-hive:/tmp/step1.sql
docker exec -i luban615-hive /opt/hive/bin/beeline \
  -u 'jdbc:hive2://localhost:10000/default' -n root --silent=true -f /tmp/step1.sql
```

| 文件 | 做什么 | 原始输出 |
|---|---|---|
| `sql/step1.sql` | 版本、建库/分区表、动态分区写入、`count`、默认 `EXPLAIN` | `raw/step1.out`；首次缺 warehouse 配置的失败回显在 `raw/step1-fail-warehouse.out` |
| `sql/step_explain.sql` | 关掉 user 格式的 `EXPLAIN`：`dt = ...` vs `substr(dt,1,7)`、实际 `count` | `raw/step_explain.out` |
| `sql/step2.sql` | 绕过 Hive 拷文件到未注册分区 → `MSCK REPAIR` → 查询 → `DROP PARTITION` 回退 | `raw/step2.out` |
| `sql/step3_acid.sql` | 事务表建表、`INSERT`、`UPDATE`、`DELETE`、更新前后查询 | `raw/step3_acid.out`；目录清单在 `raw/env.txt` 末尾 |
| `sql/step4_fail_acid_text.sql` | 用 TEXTFILE 建事务表的真实报错 | `raw/step4_fail_acid_text.out` |
| `sql/step5_cleanup.sql` | `DROP DATABASE luban615 CASCADE` | `raw/step5_cleanup.out` |

`step2` 执行前要先在容器里造一个“未注册分区”的目录并拷文件：

```bash
docker exec luban615-hive sh -c '\
  mkdir -p /opt/hive/data/warehouse/luban615.db/orders/dt=2026-10-10 && \
  cp /opt/hive/data/warehouse/luban615.db/orders/dt=2026-10-05/000000_0 \
     /opt/hive/data/warehouse/luban615.db/orders/dt=2026-10-10/000000_0'
```

每个 SQL 文件开头都带：

```sql
SET hive.metastore.warehouse.dir=file:///opt/hive/data/warehouse;
```

原因见文章：镜像里写的 `metastore.warehouse.dir` 没被识别，默认落到 `file:/user/hive/warehouse`，建库直接报 `MetaException`（`raw/step1-fail-warehouse.out`）。

### 3. 环境信息

`raw/env.txt` 记录：内核、Ubuntu、Docker、镜像 digest、Java/Hive 版本、ACID 表目录清单、资源（1 核 1.9 GiB）、清理结果。

### 4. 退（可复现的清理）

```bash
docker exec luban615-hive /opt/hive/bin/beeline \
  -u 'jdbc:hive2://localhost:10000/default' -n root --silent=true \
  -e 'SET hive.metastore.warehouse.dir=file:///opt/hive/data/warehouse; DROP DATABASE IF EXISTS luban615 CASCADE; SHOW DATABASES;'
docker rm -f luban615-hive
docker rmi apache/hive:3.1.3
```

本仓库验证时已按上述命令清理：数据库只剩 `default`，容器与镜像已删除。