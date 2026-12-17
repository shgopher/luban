# 55.3 回滚设计：可复跑示例

对应正文：[55.3 回滚设计](../../../../v2/L5-工程效能/55-发布与回滚/55.3-回滚设计.md)。

两层演示分开存放：`principle/` 是不依赖任何中间件的 Go 就绪检查器，`production/` 是在远程 k3s 上真跑回滚与失败路径的脚本。两层共用「制品保留 45 天 / 5 天、窗口 30 天、schema 41 → 42」这组数字。

## 原理版：回滚就绪检查器

文件：`principle/main.go`，只用 Go 标准库。

本机（go1.27.1 darwin/arm64）：

```bash
cd principle
GO111MODULE=off go run main.go
```

远程 Ubuntu + Docker（优先验证路径）：

```bash
mkdir -p /tmp/luban553/principle
# 把 main.go 放到 /tmp/luban553/principle/
docker run --rm -v /tmp/luban553/principle:/src -w /src \
  -e GO111MODULE=off golang:1.24-alpine \
  sh -c 'go build -o app main.go && ./app; echo EXIT=$?'
```

真实输出：

- `raw/01-local.txt`：本机 `go run`，最后多一行 `exit status 1`。
- `raw/02-remote-docker.txt`：远程 `golang:1.24-alpine`，`go build` 后执行，最后 `EXIT=1`。

两次输出逐行一致，关键汇总都是 `A=NO-GO B=GO C=NO-GO`。退出码 1 是预期结果：样本里 A 跨 contract、C 制品保留不足，检查器必须拒绝回滚。

## 生产版：k3s 真回滚

文件：`production/run-remote.sh`。验证环境：远程 Ubuntu（内核 6.8.0-48-generic）、Docker 29.10.2，集群是 k3s v1.28.2+k3s1，`kubectl` 客户端和服务端同版本。

前置：远程已有名为 `k3s-test` 的 k3s 容器；脚本通过 `docker exec k3s-test kubectl ...` 操作集群。两个 nginx 镜像 `1.27-alpine` 与 `1.26-alpine` 已拉进 k3s 的 containerd 镜像库，避免演练时受公网波动影响。

```bash
# 把 run-remote.sh 放到远程 /tmp/luban553/production/
bash /tmp/luban553/production/run-remote.sh
```

真实输出：`raw/03-remote-k3s-rollback.txt`，92 行，包含：

1. 初始 revision 1，`current_image=nginx:1.27-alpine`；
2. 换到 `nginx:1.26-alpine`，`update_seconds=5`，`image_after_update=nginx:1.26-alpine`；
3. `rollout undo` 后 `rollback_seconds=12`，`image_after_undo=nginx:1.27-alpine`；
4. 失败路径 A：`--to-revision=99` 报 `unable to find specified revision 99 in history`，退出码 1；
5. 失败路径 B：坏 tag 让 `rollout status --timeout=25s` 超时，Pod 出现 `ImagePullBackOff`，再 undo 回到 `final_image=nginx:1.27-alpine`；
6. 清理：`namespace "luban553" deleted`，`kubectl get ns | grep -c luban553` 输出 0。

## 浮动说明与清理边界

- `update_seconds=5`、`rollback_seconds=12` 只适用于那台 1 核 1.9G 的远程机器，不能当作生产 SLA；重跑时数字会漂。
- Pod 名、IP、AGE 每次都不同；判据看 `image_after_update` / `image_after_undo` / `final_image`，不是看 Pod 名。
- 脚本只创建并删除 `luban553` 命名空间；未删除远程服务器上任何既有容器、镜像、文件或其他命名空间。为共享机器安全，拉取的 nginx 镜像留在节点缓存里，没有执行清理。
- 真实数据库的 schema 回退、GitOps history rollback、跨集群切流三项未验证：缺业务数据库实例、Argo CD 实例和第二个可用集群。正文已标「未验证 + 缺什么条件」，不要把方案当证据。
