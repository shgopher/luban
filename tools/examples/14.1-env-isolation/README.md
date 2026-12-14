# 14.1-env-isolation：多环境隔离的三份可复跑证据

[14.1 多环境隔离](../../../v2/L0-运行时底座/14-环境与基础设施即代码/14.1-多环境隔离.md) 的配套代码，三块各自独立可跑：

| 目录 | 回答什么 | 依赖 | 跑法 |
|---|---|---|---|
| `principle/` | 隔离机制怎么动：连接串守卫 + 爆炸半径可达并集 | 仅 Go | `cd principle && go run .` |
| `prod/` | 上生产怎么验：Docker network 真隔离，三条路径实测 | Docker | `cd prod && sh isolate.sh` |
| `main.go` | 选哪档划算：四档成本/风险计算器 | 仅 Go | `go run .` |

## 1. 原理版（`principle/`）

纯 Go，不依赖任何中间件。`main.go` 做两件事：

1. 用 host 后缀守连接串，5 条部署清单里 2 条 `staging/dev → pg-prod.internal` 被判 VIOLATION；
2. 用「网络可达集 ∪ 凭证可达集」算爆炸半径，n=3 时前两档都是 3、只有全隔离档是 1。

两端回显：`raw-local.txt`（本机 go1.27.1/darwin arm64）、`raw-remote.txt`（远程 go1.24.5/linux amd64），`diff` 逐字一致。

## 2. 生产版（`prod/isolate.sh`）

起两个隔离 bridge 网（`luban141-prod-net` / `luban141-stg-net`），prod 网放 nginx、stg 网放 busybox 探针：

- 路径 A：把探针临时接入 prod 网 → `200 + Welcome to nginx`（同网可达）；
- 路径 B：探针回 stg 网再访问 → `BLOCKED`（名字解析不到 / 无路由）；
- 路径 C：从 stg 网 ping prod 容器 IP → `100% packet loss`。

脚本只对自己建的 `luban141-*` 资源做 `--rm`，退出时 `clean()` 自动清理，不留残留。

两端回显：`raw-local.txt`（本机 Docker server 29.9.2）、`raw-remote.txt`（远程 Docker server 29.10.2）。**浮动项**：Docker server 版本号、镜像首次 `Pulling/Digest` 日志——去掉这两类后，核心判定块 `diff` 逐字一致。

## 3. 成本账（`main.go`）

四档隔离在给定参数下的月成本、年期望损失、盈亏平衡环境数。参数是示例值（每环境 8000 元/月、共享管理面 3000 元/月、独立账号 +500、独立 VPC +1500、独立集群 +3000；单环境年事故概率 25%、单次损失 30 万），换成自己的账单即可重算。

## 浮动说明

- 成本账是纯算术，两端一致；
- 原理版是纯字符串判定，两端一致；
- 生产版的版本号与首次拉取镜像日志随环境变，判定结论不变。
