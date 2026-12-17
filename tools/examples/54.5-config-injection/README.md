# 54.5 配置注入：可复跑示例

对应正文：[54.5 配置注入](../../../v2/L5-工程效能/54-制品与部署/54.5-配置注入.md)。

## 跑法

本机（Go 1.27.1 / macOS arm64）：

```bash
cd tools/examples/54.5-config-injection
GO111MODULE=off go run ./principle --log.level=debug
APP_DB_POOL=80 APP_DB_PASSWORD=s3cr3t GO111MODULE=off go run ./principle/main.go --log.level=debug
APP_DB_POOL=80 GO111MODULE=off go run ./principle/main.go --log.level=debug
APP_DB_POOL=abc APP_DB_PASSWORD=x GO111MODULE=off go run ./principle/main.go --log.level=debug
APP_DB_POOL=80 APP_DB_PASSWORD=x APP_TYPO_POOL=90 GO111MODULE=off go run ./principle/main.go --log.level=debug
```

远端优先（Ubuntu 24.04.1 / Docker 29.10.2）。先编译静态二进制，再在 `alpine:3.20` 容器里跑，避免容器里重复编译：

```bash
# 远端目录：/root/luban545-20261217，容器内挂到 /work
cd /root/luban545-20261217
GO111MODULE=off CGO_ENABLED=0 go build -o bin/merge ./principle
docker run --name luban545-bin-ok -v /root/luban545-20261217:/work -w /work \
  -e APP_DB_POOL=80 -e APP_DB_PASSWORD=s3cr3t alpine:3.20 \
  /work/bin/merge --log.level=debug
```

其余四条路径（缺密码 / 非整数 / 未知 key / 200 KiB 环境变量）与 `/proc` 可见性、`env` 与文件热更对照，命令逐字保存在 `raw/remote-docker.txt`。

## 目录

- `principle/main.go`：四层合并 + 来源记录 + 脱敏 + fail-fast，原理版。
- `production/watch.go`：环境变量只读一次、文件每轮重读，用来对照热更边界。
- `production/envlimit/main.go`：构造 200 KiB 环境变量后 `exec`，复现 Linux 单条上限。
- `production/inspect/main.go`：打印 PID 并保持运行，供宿主机读 `/proc/<pid>/environ` 与 `cmdline`。
- `raw/remote-docker.txt`：远程 Docker 全部真实回显。
- `raw/k3s-configmap-delay.txt`：k3s v1.28.2+k3s1 上 ConfigMap 卷传播计时与 envFrom / secretKeyRef 回显。
- `raw/k3s-secret-rbac.txt`：Secret base64 与 RBAC `auth can-i` 回显。

## 真实输出摘要

| 路径 | 结果 |
|---|---|
| 完整注入 | `OK：6 个 key，2 个来自 env，1 个来自 flags`，`rc=0` |
| 缺密码 | `FAIL: db.password 为空（source=defaults）`，`rc=1` |
| 非整数 | `FAIL: db.pool="abc" 不是整数`，`rc=1` |
| 未知 key | `FAIL: 未知 key typo.pool（source=env）`，`rc=1` |
| 200 KiB 环境变量 | `exec_err=fork/exec /bin/true: argument list too long`，`rc=1` |
| `/proc` 可见性 | `environ` 里有 `APP_DB_PASSWORD=...`；`cmdline` 里有 `--db.password=...` |
| env vs 文件 | env 五轮都是 80；文件在第 5 轮从 10 变成 50 |
| k3s 卷传播 | patch 时刻 UTC 05:27:55，普通卷约 05:29:10 看到新值（约 75 秒，采样间隔 5 秒）；`subPath` 到 05:30:43 仍是旧值；env 全程不变 |
| Secret base64 | `ZGVtby1wYXNz` → `demo-pass` |
| RBAC | 授权的 ServiceAccount `yes` / `rc=0`，另一个 `no` / `rc=1` |
| envFrom + secretKeyRef | `APP_DB_POOL=10 APP_PASSWORD_SET=yes` |

## 浮动说明与边界

- k3s 卷同步时间随节点负载、kubelet 缓存 TTL 变化；正文引用的是本轮实测值，不把它当固定常量。
- 配置中心 watch 的“约 100 毫秒到秒级”没有在本轮验证：远端没有配置中心实例，正文已标“未验证 + 缺什么条件”。
- 云厂商 Secrets Manager 与 Vault 签发链路没有账号与后端，未验证。
- 远程只新建 `/root/luban545-20261217/`、命名空间 `luban545` 与 `luban545-` 前缀容器；未删除远程既有内容。
