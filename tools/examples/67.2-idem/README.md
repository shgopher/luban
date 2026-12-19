# 67.2-idem：幂等与防重（原理版 + 生产版）

对应正文：[v2/L4-组件与技术/67-交易与账务/67.2-幂等与防重.md](../../../v2/L4-组件与技术/67-交易与账务/67.2-幂等与防重.md)

两层演示：原理版是纯 Go 标准库的 4 次请求演示；生产版在 MySQL 8.4.3 里跑通入口幂等键、状态机条件更新、出口唯一约束，以及重复回调、换键重放、并发和降级开关。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：同一幂等键连发两次、换键重放一次，状态机拒绝，实际扣款次数=1 |
| `code/deploy_check.sh` | 生产版：建表、正常支付、重复回调、换键重放、两条失败路径、两组并发、降级开关 |
| `raw/00-principle-remote-docker.txt` | 远程 Ubuntu Docker / `golang:1.27.1-bookworm`（`--network none`）跑原理版的真实回显 |
| `raw/01-prod-mysql-remote.txt` | 远程 Ubuntu Docker / `mysql:8.4.3` 容器跑 `deploy_check.sh` 的完整真实回显 |
| `raw/02-env.txt` | 本轮实测环境（Ubuntu 24.04.1 / Linux 6.8 / x86_64 / 1 核 1968 MB / Docker 29.10.2） |
| `run.sh` | 一键跑原理版 + 生产版，最后清理 |
| `teardown.sh` | 只删 `luban672-mysql` 容器和 `/tmp/luban672-race.*` 临时目录 |

## 原理版（不依赖数据库）

```bash
cd principle
docker run --rm --network none -v "$PWD":/w -w /w golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

输出：

```text
第 1 次(键 PAY:order-1001): 扣款成功，流水号 T20261031001
第 2 次(键 PAY:order-1001): 重复请求，返回首次结果：扣款成功，流水号 T20261031001
第 3 次(换键 PAY:order-1001-retry): 状态不是 PAYING，拒绝扣款（当前 PAID）
第 4 次(键 PAY:order-1001): 重复请求，返回首次结果：扣款成功，流水号 T20261031001
实际扣款次数=1，订单状态=PAID
```

## 生产版（MySQL 8.4.3）

先起一个临时 MySQL 容器（钉死版本，只绑本机）：

```bash
docker run -d --name luban672-mysql \
  -e MYSQL_ROOT_PASSWORD=luban672 -e MYSQL_DATABASE=luban672 \
  -p 127.0.0.1:13307:3306 --cpus=1 --memory=512m mysql:8.4.3
until docker exec -e MYSQL_PWD=luban672 luban672-mysql mysql -uroot -e 'SELECT 1' >/dev/null 2>&1; do sleep 1; done
bash code/deploy_check.sh
```

`deploy_check.sh` 覆盖：

- 场景 1 正常支付：`affected_rows=1`，订单 `PAID`，账本 1 行；
- 场景 2 同键重复回调：`ERROR 1062 ... idem_records.PRIMARY`，返回首次结果，账本仍 1 行；
- 场景 3 换键重放：`affected_rows=0`，整体回滚，账本仍 1 行；
- 失败路径 1 去重记录先提交、业务回滚：状态 `PAYING`、去重记录写着成功、账本 0 行；删掉误写记录后同事务重做恢复；
- 失败路径 2 出口唯一约束：重复插入 `CH-20261031-001` 报 `ERROR 1062 ... uk_channel_txn`，账本仍 1 行；
- 并发 1 同键两回调：A 成功 1，B 等 A 提交后撞主键 1062，账本 1 行；
- 并发 2 不同键抢同一订单：A affected 1，B 等行锁后 affected 0 并回滚，账本 1 行；
- 可退：`idem_mode` 在 `enforce` / `degrade` 间切换，降级时跳过入口去重，状态机仍返回 0 行，账本仍 1 行。

跑完清理：

```bash
bash teardown.sh
```

## 环境说明

原始回显来自远程 Ubuntu 24.04.1（Linux 6.8.0-48-generic x86_64，1 核 / 1968 MB，Docker 29.10.2）。
`mysql:8.4.3` 与 `golang:1.27.1-bookworm` 均为钉死 tag 的官方镜像；容器和临时目录在验证后清理。