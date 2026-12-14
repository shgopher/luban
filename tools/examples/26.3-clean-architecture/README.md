# 26.3 整洁架构 · 示例区

对应节：[26.3 整洁架构](../../../v2/L2-架构风格/26-分层与依赖/26.3-整洁架构.md)。

两层演示的①层业务规则相同（仅注释不同），②层编排骨架相同；生产版多出 `Notifier` 端口，③④适配器与组装点不同：

| 层 | 目录 | 真实依赖 | 跑法 |
|---|---|---|---|
| 原理版 | `principle/` | 标准库 + 真实 JSON Lines 文件（不用内存 map） | `cd principle && go run .` |
| 生产版 | `production/` | MySQL 8.0.46 + GORM v1.31.2 / driver v1.6.0 + 真 HTTP 通知网关 | 见下 |

## 原理版：依赖方向可以 `go list` 出来

```bash
cd principle
go vet ./...
go run .
for p in entity usecase adapter; do printf '%s -> ' "$p"; go list -f '{{join .Imports ","}}' ./$p; done
```

真实回显：`raw/principle-raw.txt`。四行输出依次是首次支付、重复支付、订单不存在、换实现后的错误；
换实现只改 `main.go` 组装点那一行，②层 usecase 一个字不动。三层 import 清单里 **entity 只有 `errors`（标准库）**、
usecase 只多了 `entity`、adapter 才出现 `encoding/json`/`os`——这就是「依赖只能由外向内」在源码层面的证据。

## 生产版：真 MySQL + GORM + 真 HTTP 网关

前置：本机 Docker（或已有 MySQL 8.0），端口 56398 空闲；通知网关端口 28081 空闲。

```bash
# 1. 起库（只新建，不删任何已有对象）
docker run -d --name luban263-mysql-v2 \
  -e MYSQL_ROOT_PASSWORD=example -e MYSQL_DATABASE=clean263 \
  -p 56398:3306 mysql:8.0.46

# 2. 起通知网关替身（真 HTTP 服务，order_id 尾号 9 返回 500）
cd production
go build -o /tmp/clean263-gateway ./gateway
/tmp/clean263-gateway -addr 127.0.0.1:28081 -spool /tmp/clean263-paid-events.log

# 3. 编译主程序并一键复跑
go build -o /tmp/clean263-prod .
bash run.sh
```

真实回显：`raw/production-raw.txt`（本机 Go 1.27.1 darwin/arm64）、
`raw/production-remote-raw.txt`（远程 Ubuntu 24.04 / Go 1.24.5 linux/amd64）。两端除 Go 版本行、
鉴权报错里的客户端 IP 外，逐字一致：

- ① 正常支付 `err=<nil>`；② 重复支付 `订单已支付，不能重复支付`；③ 订单不存在 `订单 Z404 不存在`；
- ④ 网关 500 `通知网关返回 500: {"error":"gateway busy"}`；⑤ 网关不可达 `connect: connection refused`；
- spool 里只有 `A1001:paid`，A1009 因网关 500 没有通知记录，但数据库里 A1009 仍是 `PAID`——
  证明「通知失败不回滚支付」是写在②层的业务策略，不是藏在适配器里的；
- 错误 DSN 退出码 `rc=2`；`-reset` 只删 `A%` 订单，删完 `dry-run` 回到 0 行。

## 浮动说明

- `PaidAt` 用 `-fixed-time`（默认 `2026-10-24T15:00:00Z`）钉死，输入不变输出才可逐字复跑。
- 错误 DSN 回显里的 IP 随运行环境变（本机 `192.168.65.1`，远程 `172.17.0.1`）。
- `go.sum` 已入库；GORM 与 MySQL 驱动版本钉在 `production/go.mod`。
- 远程只在新建目录 `/root/luban263-review-20261213/`、新容器 `luban263-mysql-remote`（56401）与网关进程，
  未删除任何已有对象；全程公钥 BatchMode，用户密码未用未落盘。
