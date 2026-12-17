# 54.4 环境一致性 · 可复现实证

对应章节：[54.4 环境一致性](../../../v2/L5-工程效能/54-制品与部署/54.4-环境一致性.md)。

## 跑法

远程环境：Ubuntu 24.04 / Docker 29.10.2 / 镜像 `golang:1.24.5-alpine`、本地同 tag 镜像（arm64）、`alpine:3.20`（Kustomize v5.4.3 + yq v4.44.3）、`hashicorp/terraform:1.10.5`。

```bash
# 把本目录拷到远程 /root/luban544-verify-20261217 后执行
bash run-remote.sh
```

脚本只创建 `--rm` 容器：Go 程序编译到容器内 `/tmp`，Kustomize 的渲染文件在容器内 `/tmp`，Terraform 的 state 在容器内 `/work/fresh`；宿主机只留下脚本与日志。远程 VM 只有约 1.9 GiB 内存，`go run` 在该机上被 OOM 终止，所以脚本先 `go build` 再运行二进制；本机 Docker 里 `go run check_env.go` 可直接跑通，输出同一组数字。

## 目录

- `principle/check_env.go`：原理版漂移检查器，读两份 JSON 快照，比对制品、schema、编排、依赖、配置，FATAL 退出 1；`-report-only` 只报告不阻断。
- `principle/staging.json` / `prod.json`：制造五类差异的基准输入；`staging-fixed.json`：对齐后的输入。
- `verify/kustomize/`：base + staging/prod overlay；`prod-bad` 故意指错 digest，用来看 diff 的真实回显。
- `verify/terraform/main.tf`：用 `local_file` 资源模拟手改网关配置，`plan -detailed-exitcode` 检测漂移。
- `run-remote.sh`：远程一键复跑；`raw/remote-final-20261217.log`：正文引用的所有回显都出自这里。

## 真实输出摘要

- 原理版坏输入：11 项检查，FATAL 2（artifact、schema）、WARN 3（redis 小版本、多出的 `debug.profiling`、缺失的 `timeout`），退出码 1。
- 报告模式：同样 5 条 finding、同样 FATAL 2，但退出码 0。
- 修好后：10 项检查，FATAL 0 / WARN 0，退出码 0；缺失快照文件退出码 1（fail closed）。
- Kustomize：staging 渲染出 `order:sha256-9f1c2ab77d0011223344`；prod-bad 指到 `4ae90c1d...` 时 `diff` 退出 1；指回同一 digest 后退出 0。
- Terraform：手改 `timeout=5s` 后 `plan -detailed-exitcode` 退出 2（local_file 资源按 `+ create` 重建），`apply` 收敛回 `timeout=3s` 后 plan 退出 0。

## 会漂的数字

- 容器 ID、时间戳、Terraform 资源 ID（`74065aaa...`）每次都不同，正文不作为判据。
- 检查项数（11 / 10）、finding 条数（2 FATAL / 3 WARN）、退出码（1 / 2 / 0）由写死的输入决定，不随机器变化。
- Go/镜像 tag 已钉死；小版本号随镜像 tag 更新，正文把本次实测版本写明，不把小版本号当作恒定值。
