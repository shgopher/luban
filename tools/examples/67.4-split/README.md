# 67.4-split：分账、商户结算与提现

对应正文：[v2/L4-组件与技术/67-交易与账务/67.4-复式记账与账务模型.md](../../../v2/L4-组件与技术/67-交易与账务/67.4-复式记账与账务模型.md) 的「分账、商户结算与提现」一节。

两层演示：原理版是纯 Go 标准库的最大余数法分账 + T+1 结算 + 提现冻结审核程序；生产版用 MySQL 8.4.3 跑通分账规则、结算日切换、提现幂等与复核、余额不足拦截与三方余额核对。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：2 笔订单按 2% 手续费分给商户/推广员/供应商，演示 110% 比例被拒、T+1 结算、提现冻结与复核、余额不足 |
| `code/schema.sql` | 生产版表结构：`party_account`、`split_rule`、`split_order`、`split_detail`、`withdraw_order` 与 `sp_post_split`、`sp_settle`、`sp_withdraw`、`sp_review` 存储过程 |
| `code/deploy_check.sh` | 生产版验证脚本：建库、分账、T+1 结算、提现冻结/驳回/通过/重复处理/余额不足、超额规则拦截、汇总核对 |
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

核心读数：O1 100000 分手续费 2000、分账合计 98000（商户 78400 / 推广员 9800 / 供应商 9800）；O2 10001 分手续费 200、分账合计 9801（7841 / 980 / 980）；80%+20%+10%=110% 被拒；提现 50000 → REVIEW 冻结 50000，余额 36241；复核通过后 W3 提现 20000 → PAID，available 16241；成功分账合计 86241、提现成功 70000。

## 生产版（MySQL 8.4.3）

先起一个钉死版本的临时 MySQL 容器（只绑本机回环地址）：

```bash
docker run -d --name luban674s-mysql -p 127.0.0.1:13311:3306 \
  -e MYSQL_ROOT_PASSWORD=ledger674s -e MYSQL_DATABASE=ledger_split \
  mysql:8.4.3 --skip-log-bin \
  --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci
```

等 `mysqladmin ping` 通过后，用同版本客户端容器执行验证脚本：

```bash
docker run --rm --network host -v "$PWD/code":/w -w /w mysql:8.4.3 \
  bash -c 'bash deploy_check.sh'
```

`deploy_check.sh` 覆盖：O1/O2 分账（手续费 2000/200，分账合计 98000/9801）、`sp_settle('2026-12-19')` 只结 O1 一单、提现 W1 冻结后驳回恢复、同幂等键 WD-1 返回 DUPLICATE、W2 复核通过 PAID、重复复核报「提现单不是待复核状态」、W3 余额不足被拒、W4 提现 PAID、失败路径 110% 分账规则被拒且订单 0 条，最后核对总资产 107801 = 已提现 70000 + 余额 37801。

跑完清理：

```bash
docker rm -fv luban674s-mysql
```

或者直接一键跑两层：`bash run.sh`（结束自动删容器）；`bash teardown.sh` 手动清理。