# 67.6 秒杀与抢购 · 示例区

对应正文：[67.6 秒杀与抢购：库存、限购、防刷、削峰](../../v2/L4-组件与技术/67-交易与账务/67.6-秒杀与抢购.md)

## 目录

- `principle/main.go`：原理版，纯 Go 标准库，5 件库存 / 20 个买家手算三种扣减（先查后扣、原子条件扣减、预扣+异步落库与超时回补）。
- `production/seckill.lua`：生产版库存 + 限购原子扣减脚本，返回剩余库存 / `-1` 售罄 / `-2` 超限。
- `production/token.lua`：一次性令牌原子核销脚本。
- `production/schema.sql`：MySQL 8.4.3 建表与初始数据。
- `production/deploy_check.sh`：生产版可抄/可验脚本（Redis 8.10.2 + MySQL 8.4.3），包含并发扣减、限购、令牌重放、影响行数失败路径、预扣少卖与回补、降级开关、`SCRIPT FLUSH` 后的 `NOSCRIPT` 兜底。
- `run.sh` / `teardown.sh`：一键跑两层 / 清理本轮容器、网络与临时文件。
- `raw/`：远程 Ubuntu 24.04 Docker 的真实回显（`00-principle.txt`、`01-prod-check.txt`、`02-env.txt`、`03-cleanup.txt`）。

## 跑法

前置：Docker，已能拉取或本地已有 `golang:1.27.1-bookworm`、`redis:8.10.2`、`mysql:8.4.3` 三个镜像。

```bash
# 在 tools/examples/67.6-seckill 目录下
bash run.sh        # 先原理版（--network none），再生产版（Redis + MySQL）
bash teardown.sh   # 删除 luban676-* 容器、网络和 /tmp/luban676-*.txt
```

机器负载高时 MySQL 首次初始化可能需要 1–3 分钟，`deploy_check.sh` 会轮询等待；如果已有健康的 `luban676-mysql` / `luban676-redis` 容器，脚本会复用容器并清空/重建 `seckill` 库，避免重复初始化。

## 真实输出（远程 Docker）

原理版（`golang:1.27.1-bookworm --network none`）：

```text
stock=5 buyers=20
A 先查后扣: 成功 20 剩余 -15 超卖 15
B 原子条件扣减: 成功 5 剩余 0 超卖 0
C 预扣 5 落库 4 DB剩 1 少卖 1
C 超时回补 1 件后: 可售 1 DB剩 1 少卖 0
```

生产版关键回显（完整内容见 `raw/01-prod-check.txt`）：

```text
success=100 soldout=100 overlimit=0 total=200
stock:sku-100=0
u1 replay => -2 (expect -2 over limit)
u201 new user => 9 (expect 9)
token_ok=1 token_rejected=19 total=20
affected_zero=0
phantom_orders=1
zero_affected=0 zero_inserted=0
one_affected=1 one_inserted=1
after partial persist(skip u3): redis_stock=0 mysql_stock=1 orders=4
after timeout release: redis_stock=1 mysql_stock=1
EVALSHA after flush => NOSCRIPT No matching script. Please use EVAL.
EVAL fallback => 8
```

## 浮动说明

- `limit:act1:u1` 的 TTL 是“剩余秒数”，随脚本执行耗时变化（raw 中为 199，正文写 199；早先一轮为 216，属于正常浮动）。
- `EVAL fallback => 8` 依赖前一步把 `stock:sku-100` 设为 10、u201 买走 1 件后剩 9、`EVAL` 再扣 1 件，因此每次重跑都按脚本顺序得到 8。
- `SCRIPT LOAD` 返回的 SHA1 对固定脚本文本稳定（`seckill.lua` 为 `c3816232aadcc2392e62431bc354418e1db72016`）。
- 远程验证机器负载较高时，原理版采用本地交叉编译的 linux/amd64 二进制在 `golang:1.27.1-bookworm --network none` 容器内执行；读者本机可安全地直接 `go run main.go` 或执行 `bash run.sh`。