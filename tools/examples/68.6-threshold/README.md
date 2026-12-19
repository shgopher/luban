# 68.6-threshold：误杀与漏杀的权衡

对应正文：[v2/L4-组件与技术/68-风控/68.6-误杀与漏杀的权衡.md](../../../v2/L4-组件与技术/68-风控/68.6-误杀与漏杀的权衡.md)

两层演示：原理版是 37 行纯 Go 标准库手算程序（10 个样本，4 档阈值）；生产版用 Redis 7.4.12 存版本化阈值配置，加一个 Go 决策服务，验证非法配置被拒、灰度成本上涨、一条 `SET` 回滚与 Redis 失联时的 last-good 兜底。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：10 个请求（8 好 + 2 坏），算四个阈值的 FP / FN / 通过率 / 总成本，找出最低点 0.50 |
| `sim/main.go` | 仿真版：10 万好用户 + 2 千坏用户，扫阈值找最低点 0.633，用解析判据复核，算单价敏感度 |
| `production/main.go` | 生产版 Go 服务：从 Redis 读 `active` 指向的版本配置，校验 / 回退 last-good，提供 `/batch` 与 `/decide` |
| `production/deploy_check.sh` | 生产版验证脚本：起 Redis、写 v1/v2、起服务、4 条路径验证、清理 |
| `raw/00-env.txt` | 远程实测环境（Ubuntu 24.04.1 / Linux 6.8 / x86_64 / Docker 29.10.2 / Go 1.27.1 / Redis 7.4.12） |
| `raw/01-principle.txt` | 远程 `golang:1.27.1-bookworm`（`--network none`）跑原理版的回显 |
| `raw/02-sim.txt` | 远程 `golang:1.27.1-bookworm`（`--network none`）跑仿真版的回显 |
| `raw/03-prod-redis.txt` | 远程 `redis:7.4.12-alpine` + `golang:1.27.1-bookworm` 跑生产版验证的完整回显 |
| `raw/04-cleanup-remote.txt` | 远程验证后的清理记录 |
| `run.sh` / `teardown.sh` | 一键复跑三层 / 清理残留容器与网络 |

## 原理版（不依赖 Redis）

```bash
cd principle
docker run --rm --network none -v "$PWD":/w -w /w golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=on go run ./principle'
```

核心读数：`t=0.30` 成本 120；`t=0.50` FP=4、FN=0、成本 80；`t=0.70` FP=2、FN=1、成本 340；`t=0.90` FN=2、成本 600；最低成本阈值 0.50。

## 仿真版

```bash
docker run --rm --network none -v "$PWD":/w -w /w golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=on go run ./sim'
```

核心读数：最低成本阈值 0.633（FP=5701、FN=590、总成本 291020）；准确率最高阈值 0.876（98.18%、成本 511980）；解析判据反解 0.633；单价估错 2 倍阈值移动约 0.07。

## 生产版（Redis 7.4.12）

先起一个钉死版本的临时 Redis（只绑本机回环地址之外，容器间走自建网络）：

```bash
docker network create luban686-net
docker run -d --name luban686-redis --network luban686-net --rm \
  redis:7.4.12-alpine redis-server --appendonly no --save ""
```

写入配置并运行验证脚本：

```bash
docker exec luban686-redis redis-cli SET risk:threshold:v1 \
  '{"version":"v1","threshold":0.633,"cfp":20,"cfn":300}'
docker exec luban686-redis redis-cli SET risk:threshold:v2 \
  '{"version":"v2","threshold":0.900,"cfp":20,"cfn":300}'
docker exec luban686-redis redis-cli SET risk:threshold:active v1
bash production/deploy_check.sh
```

`deploy_check.sh` 覆盖：基线 v1（FP=3、FN=1、cost=360）；失败路径 1 非法阈值 v3=1.700 被拒并沿用 last-good；灰度 v2=0.900 成本涨到 600；一条 `SET active v1` 回滚恢复 360 与审计记录；失败路径 2 停掉 Redis 后服务用内存 last-good 继续决策。

跑完清理：

```bash
bash teardown.sh
```

或者直接一键跑三层：`bash run.sh`（结束自动删容器与网络）；`bash teardown.sh` 手动清理。