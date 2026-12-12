# 44.6 关系模型与范式 — 示例区

对应章节：[44.6 关系模型与范式](../../../v2/L4-组件与技术/44-数据库/44.6-关系模型与范式.md)

两层演示：原理版用 Go 判定范式级别；生产版在 MySQL 8.0.46 上复现异常、对拍 JOIN 与反范式。

## 环境

- 远程 Ubuntu 24.04.1 / Docker 29.10.2 / `mysql:8.0.46`
- 本机 Go 1.24.5（原理版）
- 容器 `luban446-mysql`，端口 13308，独立名字避开共享机他人容器

## 跑法

### 原理版（本机，无需数据库）

```bash
cd principle && go run main.go
```

输出见 `raw/principle-output.txt`。三张表结果：`player_game`=1NF、`orders_bad`=2NF、`warehouse_keeper`=3NF（违反 BCNF）。

### 生产版（远程已起容器）

先在远程起容器（版本钉死 8.0.46）：

```bash
docker run -d --name luban446-mysql \
  -e MYSQL_ROOT_PASSWORD=luban446pwd -e MYSQL_DATABASE=normaldb \
  -p 13308:3306 mysql:8.0.46 --lower_case_table_names=1
```

然后在能 `ssh <host>` 的机器上执行：

```bash
bash production/run.sh <host>
```

`run.sh` 顺序执行 `production/sql/01`～`07`，把回显写进 `raw/`。失败路径用 `--force` 收集全部报错。

## 真实回显（raw/）

| 文件 | 内容 |
|---|---|
| `principle-output.txt` | Go 判定三张表的范式级别 |
| `01-ddl.txt` | 合法 DDL 建表 + 3NF JOIN 查订单明细（3 行） |
| `02-anomalies.txt` | 2NF 更新改 2 行 / 插入 ERROR 1048 / 删除丢比赛；3NF 传递依赖改 3 行 |
| `03-bcnf.txt` | BCNF 换管理员改 2 行 / 插入 ERROR 1048 / 拆分后改 1 行 |
| `04-denormalize.txt` | 20 万评论 + 2 万用户；JOIN 0.004055s vs 单表 0.003725s；EXPLAIN；同步 10 行 |
| `05-failures.txt` | 原文非法 DDL `user_id PK` → ERROR 1064 |
| `06-failures2.txt` | 无类型 / 非主键写 PK → ERROR 1064；`tags='go'` 命中 0、`LIKE '%go%'` 命中 2 |
| `07-timing.txt` | 5 轮交替计时：JOIN 均值 0.00422s，单表 0.00213s |

## 浮动说明

- `04`/`07` 的耗时随机器负载浮动，**看量级不看绝对值**。本实验在 1.9G 内存的共享机上跑，5 轮里 JOIN 有一轮 0.007067s 是抖动，已在正文用均值处理。
- 原文课程是 MySQL 5.7 / 100 万行 / 10 倍；本机 1.9G 内存跑不动 100 万行，改用 20 万行，实测约 2 倍。正文如实标注了规模差异，没有照搬 10 倍。
- 命令行密码会打印 `mysql: [Warning] Using a password on the command line interface can be insecure.`，是警告不是错误，保留在 raw 里以示真实。

## 可退

`production/teardown.sh` 删除实验容器与库，含触发条件与共享机提醒。**本次实验未执行删除**，按共享机约定保留了全部容器与数据。
