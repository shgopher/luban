# 67.8-refund：退款与售后逆向流程

对应正文：[v2/L4-组件与技术/67-交易与账务/67.8-退款与售后逆向流程.md](../../../v2/L4-组件与技术/67-交易与账务/67.8-退款与售后逆向流程.md)

两层演示：原理版是纯 Go 标准库的幂等键防重、原路退回状态机、超时先查单、失败重试与退货单联动程序；生产版用 MySQL 8.4.3 跑通部分/多次/全额退款、超退拦截、退货未收货拦截、在途占用、重复回调不重复入账与反向凭证核对。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：O-9001 三次部分退款直到退满，O-9002 部分+剩余全额，O-9003 退货单未收货被拒；超退与重复键演示 |
| `code/schema.sql` | 生产版表结构：`pay_order`、`return_order`、`refund_order`、`refund_attempt`、`refund_voucher` 与 `sp_apply_refund`、`sp_refund_event` 存储过程 |
| `code/deploy_check.sh` | 生产版验证脚本：建库、R1–R10 正常/幂等/超时查单/失败重试/超退/未收货/在途占用、重复成功回调、汇总核对 |
| `raw/00-env.txt` | 远程实测环境（Ubuntu 24.04.1 / Linux 6.8 / x86_64 / Docker 29.10.2 / MySQL 8.4.3 / Go 1.27.1） |
| `raw/01-principle-docker.txt` | 远程 Ubuntu Docker / `golang:1.27.1-bookworm` 跑原理版的回显 |
| `raw/02-prod-mysql.txt` | 远程 Ubuntu Docker / `mysql:8.4.3` 跑 `deploy_check.sh` 的完整回显 |
| `raw/03-cleanup-remote.txt` | 远程验证后的清理记录 |
| `run.sh` / `teardown.sh` | 一键复跑两层演示 / 清理容器与匿名数据卷 |

## 原理版（不依赖数据库）

```bash
cd principle
docker run --rm --network none -v "$PWD":/w -w /w golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

核心读数：K1 退 12000 → K1 重复返回首次结果 → K3 10000 → K4 8000（O-9001 退满 30000/30000）；K5 超退被拒、K8 未收货被拒；O-9002 退 4000 + 剩余 6000 退满；成功 5 笔 40000 分，渠道调用 6 次、查单 1 次、被拒 2、重复 1；原收款 45000、退款 40000、净留存 5000；RT1 RECEIVED、RT2 WAITING，O-9003 剩余可退 5000。

## 生产版（MySQL 8.4.3）

先起一个钉死版本的临时 MySQL 容器（只绑本机回环地址）：

```bash
docker run -d --name luban678-mysql -p 127.0.0.1:13313:3306 \
  -e MYSQL_ROOT_PASSWORD=refund678 -e MYSQL_DATABASE=refund_db \
  mysql:8.4.3 --skip-log-bin \
  --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci
```

等 `mysqladmin ping` 通过后，用同版本客户端容器执行验证脚本：

```bash
docker run --rm --network host -v "$PWD/code":/w -w /w mysql:8.4.3 \
  bash -c 'bash deploy_check.sh'
```

`deploy_check.sh` 覆盖：R1 成功入账反向凭证 12000、R2 同幂等键返回 DUPLICATE、R3 超时 → UNKNOWN → 查单成功、R4 失败释放后同键重试成功、失败路径 1 已退满再退报「超退：剩余可退 0」、R6/R7 部分+剩余全额、失败路径 2 退货单 WAITING 报「退货单未收货，不能退款」、R9 在途 8000 时 R10 报「超退：剩余可退 2000」、查单失败释放后重试成功、重复成功回调返回 ALREADY_SUCCESS，汇总：成功 6 笔 43000 分 = 反向凭证 43000，原收款 55000 净留存 12000。

跑完清理：

```bash
docker rm -fv luban678-mysql
```

或者直接一键跑两层：`bash run.sh`（结束自动删容器）；`bash teardown.sh` 手动清理。