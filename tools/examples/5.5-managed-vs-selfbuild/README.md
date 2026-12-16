# 5.5 托管服务与自建的取舍 · 示例区

配套正文：`v2/L0-运行时底座/5-云计算基础/5.5-托管服务与自建的取舍.md`

本目录给出两层演示，都能在干净环境里复跑。所有数字来自下列真实回显，没有手填「期望输出」。

## 原理版：成本拐点模型

`main.go` 是一个纯标准库的 Go 程序，把正文的年度总代价模型写成可改参数的代码：自建 = 人力 + 工具 + 机器×N；托管 = 出口 + 请求 + 人力 + 单价×N。默认参数下拐点落在 6 个节点、50 万/年；程序还演示两个常见错算：人力记 0、出口流量低估。

```bash
GO111MODULE=off go run main.go
```

三端逐字一致（退出码 0，输出逐字相同）：

| 环境 | 版本 | 回显 |
|---|---|---|
| 本机 | go1.27.1 / darwin | [`raw/local-go1.27.txt`](raw/local-go1.27.txt) |
| 远程 Ubuntu | go1.24.5 / linux | [`raw/remote-native-go1.24.txt`](raw/remote-native-go1.24.txt) |
| Docker | golang:1.24-alpine（本机） | [`raw/local-docker-go1.24.txt`](raw/local-docker-go1.24.txt) |

远程 Docker 那一路本次未跑成：远程宿主在验证时段 load 60–64、`golang:1.24-alpine` 容器创建一直停在空输出、16 分钟未返回，按用户给定的「远程优先 → 远程 Docker → 本地 → 本地 Docker」优先级退到本地 Docker；本地 Docker 与两端逐字一致。远程原生 Go 一路已验证，故三端结论仍成立。这是环境限制，不是模型差异。

## 生产版：自建 PostgreSQL 的备份—误删—恢复演练

`prod/run-pg.sh` 用 Docker + `postgres:16-alpine` 跑一遍真实流程：起库 → 改参数（控制权）→ 建表插数据 → `pg_dump` 备份 → `DROP TABLE` 误删 → `pg_restore` 恢复 → 两条失败路径（备份文件损坏、口令错误）→ 删自建容器可退。这一段证明正文的核心论断：备份动作厂商能做，恢复演练永远是你的。

```bash
bash prod/run-pg.sh
```

补充脚本 `prod/restore-new-db.sh` 验证备份文件魔数（`PGDMP`）、`pg_restore -l` 清单，以及恢复到新库后「数据在新库、原库表数为 0」——对应正文开场「恢复实例地址/库名变了」的坑。跑它前需先起一个装好 `orders` 表与两行数据、`pg_dump -Fc` 出 `backup2.dump` 的临时容器（脚本头部注释与下方 raw 记录了完整前置步骤）。

- 环境：Docker 29.9.2（本机），镜像 `postgres:16-alpine`（`sha256:74da1b01…`，镜像内 PostgreSQL 16.16）。
- 完整回显：[`raw/local-docker-pg.txt`](raw/local-docker-pg.txt)、[`raw/local-docker-restore-newdb.txt`](raw/local-docker-restore-newdb.txt)。
- 关键行：`before: 128MB` → `after restart: 64MB`（自建改参数要自己安排重启）；误删后 `ERROR: relation "orders" does not exist`；恢复后两行数据原样回来；损坏备份报 `pg_restore: error: did not find magic string in file header`；口令错误报 `FATAL: password authentication failed for user "postgres"`（走容器桥接 IP 才触发 scram，镜像对 127.0.0.1 默认 trust）。
- 边界：本示例只演示「自建侧」的真实运维动作。云托管侧的控制台备份按钮、参数组白名单、SLA 条款本次没有云账号，**未验证**——缺的是一个可登录的云数据库实例与厂商合同。正文对这部分只给判据与链接，不编造回显。
- 清理：脚本结尾只 `docker rm -f luban55-pg`（本脚本自建的容器）；`WORK=/tmp/luban55-pg` 的备份文件保留供核对，需人工确认后再删。远程本次只建过 `/root/luban55-20261216/` 与临时容器（卡住未创建成功），未删远程任何既有内容。

## 目录

```
main.go                          原理版源码
prod/run-pg.sh                   生产版脚本
prod/restore-new-db.sh           生产版补充：魔数 / 清单 / 恢复到新库
raw/local-go1.27.txt             原理版·本机
raw/remote-native-go1.24.txt     原理版·远程原生
raw/local-docker-go1.24.txt      原理版·本地 Docker
raw/local-docker-pg.txt          生产版·PostgreSQL 全流程回显
raw/local-docker-restore-newdb.txt 生产版·魔数/清单/新库恢复回显
```
