# 13.3-exposure：默认拒绝、可达性与暴露清单

[13.3 网络隔离与最小暴露面](../../../v2/L0-运行时底座/13-基础设施安全/13.3-网络隔离与最小暴露面.md) 的配套证据。四份材料彼此独立，复制出去都能单独跑：

| 材料 | 回答什么 | 跑法 |
|---|---|---|
| `principle/main.go` | 默认拒绝 + 白名单下，从 internet 出发能到谁 | `cd principle && go run .` |
| `main.go` | 14 条暴露记录怎么按可达范围 / 认证 / 类型定级 | `go run .` |
| `prod/isolate.sh` | 真网络上「全通 → 收敛 → 白名单」的可达性变化 | `sh prod/isolate.sh` |
| `raw.txt` | 本机与远程两端原始回显，逐字保留 | 只读 |

## 前置与版本

- Go：本机 go1.27.1（darwin/arm64），远程 go1.24.5（linux/amd64）；两份 Go 程序无第三方依赖，`go.mod` 里只声明 `go 1.24`。
- Docker：本机 29.9.2，远程 29.10.2；镜像 `nginx:1.27-alpine`、`busybox:1.36`（脚本未拉到时会隐式拉取）。
- 演练只创建 `luban133-` 前缀的容器与网络，不碰任何已有资源。

## 输出节选

原理版：

```text
== 可达性（六节点拓扑，起点 internet）==
全通：可达目标 5 [admin app db waf web]（连起点共 6 节点，走过 6 条边）
收敛：可达目标 4 [app db waf web]（连起点共 5 节点，放行 4 条边）
关键边 internet->admin->db：全通 true / 收敛 false
```

清单检查器：

```text
== 汇总 ==
  条目总数 14；互联网可达 7 条（50%）
  P0 3 条 / P1 5 条 / P2 4 条 / P3 2 条
```

生产版演练：

```text
== 路径 A：全通（所有节点接进同一张网） ==
  internet -> waf:80       200
  internet -> db:3306      200
  internet -> admin:8443   200
== 路径 B：默认拒绝（收敛回白名单拓扑） ==
  internet -> waf:80       200
  internet -> db:3306      BLOCKED
  internet -> admin:8443   BLOCKED
== 路径 C：白名单放行（业务同网仍通） ==
  app      -> db:3306      200
  internet -> db:3306      BLOCKED
```

## 浮动项与双端一致性

Docker server 版本号会随环境变化，是唯一的浮动项；去掉那一行后，本机与远程的三组回显逐字一致，sha1 分别是：

- 可达性程序：`06e1b9da4689acad8f854edad3a28fd280609d74`
- 清单检查器：`c6a0e2e935a4a64f6be776a9f5835e22ed1bf38c`
- Docker 演练：`c6f112aea2f76e242ba2022adde9bb28e3edf1e9`

首次拉镜像的日志、容器 ID、IP 地址也都属于浮动项，脚本不把它们打进判定输出。busybox httpd 默认没有首页，访问存在但返回 404，会被 wget 判为失败；脚本先写入 `/etc/index.html`，让 `200` 只表示真连通。

## 失败路径与可退

- 镜像没拉下来：`docker run` 报 `Unable to find image`，此时路径 A 也会失败；先看 `docker ps` 里容器在不在，再判断是不是隔离生效。
- 路径 A 后忘了断开 `all` 网：路径 B 仍显示 `200`；判据是脚本里的 `docker network disconnect` 有没有执行。
- 可退命令写在演练输出末尾，但脚本**不自动执行删除**：远程实测创建的 `luban133-*` 容器与网络原样保留，需要清理时由使用者确认后手动运行那两行。脚本只碰自己建的前缀资源。
