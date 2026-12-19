# 67.4-ledger：复式记账与账务模型

对应正文：[v2/L4-组件与技术/67-交易与账务/67.4-复式记账与账务模型.md](../../../v2/L4-组件与技术/67-交易与账务/67.4-复式记账与账务模型.md)

两层演示：原理版是纯 Go 标准库的 5 张凭证手算程序；生产版用 MySQL 8.4.13 跑通凭证、分录、触发器不可改、借贷不平回滚、重复提交拦截与备份恢复。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：5 张凭证、10 条分录（含 V4 冲正），校验借贷平衡并算四个账户余额，最后演示 V6 借贷不平被拒绝 |
| `code/schema.sql` | 生产版表结构：`account`、`voucher`、`entry`、防改触发器与 `sp_post_voucher` 存储过程 |
| `code/deploy_check.sh` | 生产版验证脚本：建库、5 张凭证入账、试算平衡、总分核对、3 条失败路径、备份恢复 |
| `raw/00-env.txt` | 远程实测环境（Ubuntu / Linux 6.8 / x86_64 / 1 核 / 1968 MB / Docker 29.10.2 / MySQL 8.4.13 / Go 1.27.1） |
| `raw/01-principle-docker.txt` | 远程 Ubuntu Docker / `golang:1.27.1-bookworm`（`--network none`）跑原理版的回显 |
| `raw/02-prod-mysql.txt` | 远程 Ubuntu Docker / `mysql:8.4.13` 跑 `deploy_check.sh` 的完整回显 |
| `raw/03-cleanup-remote.txt` | 远程验证后的清理记录 |
| `run.sh` / `teardown.sh` | 一键复跑两层演示 / 清理容器与匿名数据卷 |

## 原理版（不依赖数据库）

```bash
cd principle
docker run --rm --network none -v "$PWD":/w -w /w golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

核心读数：凭证 5 张、分录 10 条、借方合计=贷方合计=240000 分、差额 0；余额（分）：渠道备付金 98000、商户待结算 2000、商户可提现 98000、手续费支出 2000；V6 借贷不平（100000 vs 99000）被拒绝。

## 生产版（MySQL 8.4.13）

先起一个钉死版本的临时 MySQL 容器（只绑本机回环地址）：

```bash
docker run -d --name luban674-mysql -p 127.0.0.1:13308:3306 \
  -e MYSQL_ROOT_PASSWORD=ledger -e MYSQL_DATABASE=ledger \
  mysql:8.4.13 --skip-log-bin \
  --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci
```

等 `mysqladmin ping` 通过后，用同版本客户端容器执行验证脚本：

```bash
docker run --rm --network host -v "$PWD/code":/w -w /w mysql:8.4.13 \
  bash -c 'bash deploy_check.sh'
```

`deploy_check.sh` 覆盖：建表与四个账户、V1–V5 入账（含 V3 错记 200 元、V4 冲正、V5 重记 20 元）、每张凭证借贷核对、日终试算平衡、总分核对、失败路径 1 借贷不平整张回滚（ERROR 1644）、失败路径 2 改已记账分录被触发器拒绝（ERROR 1644）、失败路径 3 同一业务单号重复提交被唯一索引拦住（ERROR 1062）、mysqldump 备份并恢复到新库核对。

跑完清理：

```bash
docker rm -fv luban674-mysql
```

或者直接一键跑两层：`bash run.sh`（结束自动删容器）；`bash teardown.sh` 手动清理。