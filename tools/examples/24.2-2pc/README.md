# 24.2-2pc：2PC 与恢复协议的可跑现场

对应正文：[24.2 2PC 与恢复协议](../../../v2/L1-分布式原理/24-分布式事务/24.2-2PC与恢复协议.md)。

两层演示，彼此独立可跑：

| 层 | 文件 | 跑法 | 回答什么 |
|---|---|---|---|
| 原理版 | `principle/main.go` | `GOFLAGS=-p=1 go run main.go` | 参与者状态机 idle→prepared→committed/aborted，三场景消息数，原子性与阻塞窗口 |
| 生产版（真实 MySQL XA） | `production/run.sh` | `bash production/run.sh <容器名> <root密码>` | 真实 XA START/END/PREPARE/COMMIT/ROLLBACK、XA RECOVER 悬挂事务、presumed abort 恢复、两条失败路径 |

## 环境与版本

- 原理版：本机 macOS / Apple M1 / Go 1.27.1，`GOFLAGS=-p=1` 限制并行编译避免内存不足，不依赖外部组件。
- 生产版：远程服务器 `189.24.91.75`（Ubuntu 24.04 / 内核 6.8.0 / Docker 29.10.2），复用已有容器 `luban251-mysql`（MySQL 8.0.46，镜像 `mysql:8.0.46`），未新建、未删除任何容器 / 镜像 / 库表。只建并写两张本次实验表 `luban242_a.acc`、`luban242_b.acc`，未碰任何已有数据。
- 远程登录用已配置的公钥 `BatchMode`，密码未写入任何文件。
- 远程内存仅约 2GB 且被其它实验占用（可用一度只剩 49MB），最后一次余额复位的 SSH 连接出现 banner 超时，该连接的输出未进 raw；核心三场景 + 两条失败路径均已跑完并留存。

## 跑法

```bash
# 原理版（本机）
cd tools/examples/24.2-2pc
GOFLAGS=-p=1 go run principle/main.go

# 生产版（在一台有 MySQL 8.0 的机器上；容器名与密码按实际替换）
# 前置：容器内有 luban242_a/luban242_b 两库，各一张 acc(id INT PRIMARY KEY, bal INT) ENGINE=InnoDB，
#      各一行 (1,1000)/(1,2000)。先按 production/run.sh 顶部说明建表。
bash production/run.sh luban251-mysql "$MYSQL_ROOT_PASSWORD"
```

`run.sh` 只对自己建的两张表做 UPDATE，不删任何对象；每次场景前 reset 余额到 1000/2000，收尾也 reset。要完全只读，去掉脚本里的 UPDATE 行即可（但那样看不到余额变化）。

## 真实输出与读数

原始回显在 `raw/`：

- `principle-go-run-2026-12-13.txt`：原理版三场景，消息数 8 / 4 / 8（2 个参与者）。
- `production-xa-2026-12-13.txt`：生产版真实回显，含 `XA RECOVER` 列出的 g1a/g1b、g2a/g2b 悬挂事务，以及 `ERROR 1397 (XAE04): XAER_NOTA: Unknown XID`、`ERROR 1062 (23000): Duplicate entry '1' for key 'acc.PRIMARY'` 等真实报错。

关键读数（生产版）：

- 场景一：`XA PREPARE` 后 `XA RECOVER` 能看到 g1a/g1b 两条 prepared；`XA COMMIT` 后余额 A=900 / B=2100，`XA RECOVER` 为空。
- 场景二：`XA PREPARE` 后断连，新连接 `XA RECOVER` 列出 g2a/g2b，余额仍是 A=900 / B=2100（改动未生效）；`XA ROLLBACK` 后 RECOVER 为空、余额不变——这就是 presumed abort 的恢复动作。
- 场景三：g3a 用主键冲突（1062）模拟投 no，`XA ROLLBACK g3b/g3a` 后余额 A=1000 / B=2000，无悬挂。
- 失败路径一：`XA START` 后未 PREPARE 就断连，新连接 `XA RECOVER` 查不到 g4a，余额回到 1000（active 事务随连接自动回滚）。
- 失败路径二：`XA COMMIT "no-such-xid"` 报 `XAE04: Unknown XID`。

## 口径说明

- 原理版用 2 个参与者，"消息数"按"每次协调者→参与者算 1 条、参与者→协调者算 1 条"计：正常/abort 是 2×4=8，崩溃是 2×2=4。原稿"3 个参与者、7 条消息"的口径未给出可复跑代码，本示例区以这里的可复跑口径为准，正文数字与之一致。
- 生产版用两个库 `luban242_a` / `luban242_b` 模拟两个独立参与者（各自的 XA branch），在同一 MySQL 实例上跑；真实跨机 XA 的协调者还要额外处理网络连接，本协议部分不变。
