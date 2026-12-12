# 44.0 MySQL 上手：建表、增删改查与索引 —— 示例区

正文：[v2/L4-组件与技术/44-数据库/44.0-MySQL上手.md](../../v2/L4-组件与技术/44-数据库/44.0-MySQL上手.md)

## 实测环境（版本钉死）

| 组件 | 版本 | 来源 |
|---|---|---|
| 操作系统 | Ubuntu 24.04.1 LTS（1 核 / 2 GB，机器上还跑着 k3s 等其他组件） | 实验机 |
| Docker | 29.10.2 | 实验机 |
| MySQL | **8.4.6**（`mysql:8.4.6` 镜像） | docker pull |
| MySQL 客户端（宿主机） | 8.0.46（`apt-get install -y mysql-client-core-8.0`） | Ubuntu 仓库 |
| Go | 1.27.1（`/opt/go1.27.1`） | 实验机 |
| gorm.io/gorm | v1.31.2 | go.mod |
| gorm.io/driver/mysql | v1.6.0（go-sql-driver v1.8.1） | go.mod |

容器启动参数里有两个是为这台 2 GB 小机压的：`--performance-schema=OFF`、`--innodb-buffer-pool-size=64M`（这台机器还跑着别的组件，内存只有约 400 MB 余量）。生产机器不需要这两项。端口只发布到 `127.0.0.1`，不暴露公网。

## 目录

```
setup.sh          装 + 起：docker pull + docker run + 就绪探测（含「初始化实例」陷阱的复检逻辑）
connect.sh        进入容器内交互式 mysql 客户端（带 mysql> 提示符）
teardown.sh       退：停容器、删容器、删命名卷、两项确认
run.sh            全流程复跑（setup → SQL → GORM → 灌数据 → EXPLAIN → 失败路径 → 退场）
sql/01-basics.sql       建库、建表、INSERT/SELECT/WHERE/UPDATE/DELETE/JOIN/SHOW CREATE TABLE
sql/02-appuser.sql      建应用账号 lab@'%'，最小授权 shop.*
sql/03-explain.sql      索引前后 EXPLAIN / EXPLAIN ANALYZE 对比 + 「有索引也不用」反例
gorm-demo/main.go       GORM 增删改查，logger.Info 打印它实际生成的 SQL（与手写 SQL 对照）
seed/main.go            灌数据：1000 用户 + 100000 订单（随机源固定为 42，结果可复现）
principle/main.go       原理版：内存 10 万行，全表扫描 vs 排序 + 二分
fail/fail.sh            三条失败路径，各带真实报错
raw/*.txt               全部真实输出（下表逐个对应）
```

## raw/ 索引

| 文件 | 内容 | 关键输出 |
|---|---|---|
| 01-install.txt | 装/起/连/验 | `ready after probe #8 (recheck passed)`、docker logs `ready for connections ... port: 3306`、`SELECT VERSION()` → 8.4.6、`SHOW DATABASES` |
| 02-basics.txt | 建库建表 + 增删改查 + JOIN | `SHOW TABLES`、各查询结果表、`SHOW CREATE TABLE users` |
| 03-duplicate-key.txt | 主键冲突 | `ERROR 1062 (23000) at line 1: Duplicate entry '1' for key 'users.PRIMARY'` |
| 04-appuser.txt | 应用账号 + 宿主机客户端 | `CURRENT_USER()` → `lab@%` |
| 05-gorm.txt | GORM 增删改查（打印生成的 SQL） | INSERT/SELECT/UPDATE/DELETE 逐条 + 删除后 `record not found` |
| 06-seed.txt | 灌 1000 用户 + 10 万订单 | `users=1000 orders=100000 插入耗时=15.306s` |
| 07-explain.txt | 索引前后 EXPLAIN 对比 + 反例 | 无索引 `type=ALL rows=98239`（ANALYZE actual 0.374..64.2）；建索引后 `type=ref rows=94`（actual 0.238..0.421）；`amount > 0` 反例 `possible_keys 有、key=NULL、type=ALL` |
| 08-principle.txt | 原理版输出 | 8 行小表二分逐步手算；10 万行全表扫描 106.1µs vs 二分 17 步 881ns（建索引排序 12.2ms） |
| 09-fail.txt | 三条失败路径 | `ERROR 2003 (HY000) ... (111)`、`ERROR 1045 (28000) ... (using password: YES)`、`ERROR 1040 (08004): Too many connections` |
| 10-teardown.txt | 退场 | `docker stop / rm -v / volume rm`，两项 `(no ...)` 确认 |

## 复跑说明

1. 找一台有 Docker 的 Linux 机器（2 GB 内存够用），把本目录传上去；
2. `bash run.sh` —— 从装到退一条命令跑完；
3. 交互式连接那一步（`bash connect.sh`）需要真终端，脚本环境里跳过，可单独执行；
4. 耗时类数字（插入耗时、EXPLAIN ANALYZE 的 actual time、原理版计时）每次运行会浮动；行数、命中数、报错原文应一致（seed 的随机源固定为 42）。
5. `mysql -uroot -pLab44Root` 这类命令会打印 `Using a password on the command line interface can be insecure` 警告——这是 MySQL 自己在提醒命令行传密码不安全，实验环境可接受，生产用配置文件或密管。

## 环境坑（这台实验机上真实踩到的）

- MySQL 容器**首次启动**会先起一个「初始化实例」建系统库，完了关掉再起正式实例：就绪探测在初始化实例上也会成功，直接连会被 `ERROR 2002 (HY000): Can't connect to local MySQL server through socket (2)` 打脸。`setup.sh` 的探测是「成功后睡 5 秒复检一次」。
- **root 有 CONNECTION_ADMIN 豁免名额**：把 `max_connections` 压到 1 后，root 依然能连进来（这恰好是演示「应用账号不用 root」的理由）。`Too many connections` 要用没有管理权限的 `lab` 账号才触发得到。
- `docker rm -v` **只删匿名卷**，命名卷（`mysql44-data`）要显式 `docker volume rm`。
