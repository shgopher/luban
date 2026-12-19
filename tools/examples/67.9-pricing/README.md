# 67.9-pricing：计价、优惠与分摊

对应正文：[v2/L4-组件与技术/67-交易与账务/67.9-计价、优惠与分摊.md](../../../v2/L4-组件与技术/67-交易与账务/67.9-计价、优惠与分摊.md)

两层演示：原理版是纯 Go 标准库的满减/折扣互斥选优、券门槛校验、会员折扣、最大余数法分摊与按实付退款程序；生产版用 MySQL 8.4.3 跑通计价落库、优惠明细、商品级分摊、券核销与整单全退返还、超退拦截与汇总核对。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：方案 A（18000 小计，满减 P1 3000 + 店铺券 2000 + 会员 95 折 650，实付 12350，分摊 6861/3431/2058）与方案 B（10000 小计，9 折 1000 + 会员 450，实付 8550）；整单退款与券返还 |
| `code/schema.sql` | 生产版表结构：`promotion`、`coupon`、`order_item`、`order_price`、`order_discount`、`discount_alloc`、`item_refund` 与 `sp_price_order`、`sp_refund_item` 存储过程 |
| `code/deploy_check.sh` | 生产版验证脚本：建库、方案 A/B 计价、券重复核销拦截、按分摊实付退款、整单全退返还券、重复退款拦截、汇总核对 |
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

核心读数：方案 A 小计 18000，满减组互斥选 P1(3000) 拒 D2(1800)，店铺券 C1 抵 2000，会员 95 折基数 13000 优惠 650，实付 12350；分摊 A 10000→3139→6861、B 5000→1569→3431、C 3000→942→2058，分摊合计 5650 差 0；按分摊退 B→A→C 累计 12350，整单全退 C1=RETURNED，再退 100 超上限 true。

## 生产版（MySQL 8.4.3）

先起一个钉死版本的临时 MySQL 容器（只绑本机回环地址）：

```bash
docker run -d --name luban679-mysql -p 127.0.0.1:13314:3306 \
  -e MYSQL_ROOT_PASSWORD=pricing679 -e MYSQL_DATABASE=pricing_db \
  mysql:8.4.3 --skip-log-bin \
  --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci
```

等 `mysqladmin ping` 通过后，用同版本客户端容器执行验证脚本：

```bash
docker run --rm --network host -v "$PWD/code":/w -w /w mysql:8.4.3 \
  bash -c 'bash deploy_check.sh'
```

`deploy_check.sh` 覆盖：OA 计价落库（subtotal 18000 / discount 5650 / paid 12350，分摊 5650=5650，CP-1 USED）、OB 未达门槛券被拒（discount 1450 / paid 8550，CP-UNREACH UNUSED）、失败路径 OC 用已核销 CP-1 报「优惠券已使用，不能重复核销」且 0 行落库、退 B 3431 → A 6861 → C 2058 后 CP-1 RETURNED、失败路径重复退 B 报「重复退款：该商品已退，超过可退上限」、退款合计 12350 = 实付 12350。

跑完清理：

```bash
docker rm -fv luban679-mysql
```

或者直接一键跑两层：`bash run.sh`（结束自动删容器）；`bash teardown.sh` 手动清理。