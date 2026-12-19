# 67.1-txnstate：交易流程三件套（单据 + 状态机 + 流水）

对应正文：[v2/L4-组件与技术/67-交易与账务/67.1-交易流程建模.md](../../../v2/L4-组件与技术/67-交易与账务/67.1-交易流程建模.md)

两层演示：原理版是纯 Go 标准库的 2 张单据 / 8 个事件回放；生产版用 MySQL 8.4.13 把状态白名单、单据与只增流水落到数据库。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：P1 支付并退款、P2 超时关单，3 次非法迁移被拒，流水回放校验单据 |
| `code/deploy_check.sh` | 生产版：建表、装白名单、存储过程 `move_doc`、正常链路、两条失败路径、ROLLBACK 演练 |
| `raw/00-principle-docker.txt` | 远程 Ubuntu Docker / `golang:1.27.1-bookworm`（`--network none`）跑原理版的真实输出 |
| `raw/01-prod-mysql.txt` | 远程 Ubuntu Docker / `mysql:8.4.13` 跑 `deploy_check.sh` 的完整输出 |
| `raw/02-env.txt` | 本轮实测环境（Ubuntu 24.04.1 / 单核 / 1968 MB / Docker 29.10.2 / Go 1.27.1 / MySQL 8.4.13） |
| `raw/03-cleanup-remote.txt` | 远程验证后的清理记录（容器与临时目录已删除） |

## 原理版（不依赖数据库）

```bash
cd principle
docker run --rm --network none -v "$PWD":/w -w /w golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

核心读数：5 条合法流水、3 次非法迁移被拒；P1 从 `INIT` 回放到 `REFUNDED`、P2 回放到 `CLOSED`，都与单据状态一致。

## 生产版（MySQL 8.4.13）

先起一个临时 MySQL 容器（钉死版本，只绑本机）：

```bash
docker run -d --name luban671-mysql -e MYSQL_ROOT_PASSWORD=luban671 \
  -p 127.0.0.1:13367:3306 mysql:8.4.13 \
  --innodb-buffer-pool-size=64M --skip-log-bin --performance-schema=OFF
until docker exec -e MYSQL_PWD=luban671 luban671-mysql \
  mysql -h127.0.0.1 -uroot -e 'SELECT 1' >/dev/null 2>&1; do sleep 0.5; done
docker run --rm --network host -v "$PWD/code":/w -w /w mysql:8.4.13 \
  bash deploy_check.sh
```

`deploy_check.sh` 覆盖：4 张表（`payments` / `txn_transitions` / `payment_flows` / `channel_flows`）、存储过程 `move_doc` 的行锁 + 白名单校验 + 改单写流水 + 失败自动 `ROLLBACK`、3 次非法迁移（`PAID→PAYING`、`REFUNDED→PAID`、`CLOSED→PAID`）、渠道重复回调唯一键拦截、事务 `ROLLBACK` 演练。

跑完清理：

```bash
docker rm -f luban671-mysql
```

## 会漂的数

- `flow_id` 在重跑时会因 `AUTO_INCREMENT` 重新从 1 开始（脚本先 `DROP DATABASE`）；正文只引用 5 条流水的条数与状态，不依赖自增号跨轮稳定。
- `updated_at` 是当前时间，不写进正文；版本列、状态、流水条数固定。
- 实测服务器为单核共享机，执行耗时随负载变化，本文只引用确定性的查询结果。