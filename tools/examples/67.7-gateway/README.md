# 67.7-gateway：支付网关与渠道路由

对应正文：[v2/L4-组件与技术/67-交易与账务/67.7-支付网关与渠道路由.md](../../../v2/L4-组件与技术/67-交易与账务/67.7-支付网关与渠道路由.md)

两层演示：原理版是纯 Go 标准库的渠道路由（费率/限额/日额度/证书/熔断）、超时查单、回调验签与防重放程序；生产版用 MySQL 8.4.3 跑通路由、通道降级、熔断、回调验签（openssl 真实 HMAC-SHA256）与对账汇总。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：按费率低到高选通道，校验单笔/日限额、证书有效期、熔断；超时查单 NOT_FOUND/SUCCESS 两种结局；回调接受/重放/验签失败/过期 |
| `code/schema.sql` | 生产版表结构：`channel`、`payment_order`、`channel_attempt`、`callback_event`、`callback_audit` 与路由函数、支付/回调存储过程 |
| `code/deploy_check.sh` | 生产版验证脚本：建库、O1–O10 路由与失败路径、幂等键重复、通道禁用与恢复、回调四类验签、汇总核对 |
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

核心读数：O1/O2 走微信（各 30000，fee 114），O3 走支付宝（30000，fee 135）；O4 支付宝超时查单 NOT_FOUND → PAY_FAILED；O5 超时查单 SUCCESS → PAID 不重扣（fee 270），支付宝 failCount=2 熔断；O6/O7 走银联（60000 fee 330、400000 fee 2200）；成功 6 笔总手续费 3163 分，微信 2 笔/60000、支付宝 2 笔/90000、银联 2 笔/460000；回调 CB1 接受、CB2 重放、CB3 验签失败、CB4 时间戳过期。

## 生产版（MySQL 8.4.3）

先起一个钉死版本的临时 MySQL 容器（只绑本机回环地址）：

```bash
docker run -d --name luban677-mysql -p 127.0.0.1:13312:3306 \
  -e MYSQL_ROOT_PASSWORD=gateway677 -e MYSQL_DATABASE=payment_gw \
  mysql:8.4.3 --skip-log-bin \
  --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci
```

等 `mysqladmin ping` 通过后，用同版本客户端容器执行验证脚本：

```bash
docker run --rm --network host -v "$PWD/code":/w -w /w mysql:8.4.3 \
  bash -c 'bash deploy_check.sh'
```

`deploy_check.sh` 覆盖：O1–O7 路由与费率、重复幂等键返回首次结果、失败路径 1 银联证书过期且无其他可用通道报「无可用通道」、失败路径 2 微信 DOWN 时降级到支付宝、恢复熔断后再路由到支付宝、回调 ACCEPT/REPLAY/BAD_SIGN/EXPIRED 四种结果，最终成功 8 笔、总手续费 3433 分，支付宝 4 笔/150000、银联 2 笔/460000、微信 2 笔/60000。

跑完清理：

```bash
docker rm -fv luban677-mysql
```

或者直接一键跑两层：`bash run.sh`（结束自动删容器）；`bash teardown.sh` 手动清理。