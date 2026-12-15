# 9.4 预热、刷新与失效 · 示例区

对应正文：[9.4 预热、刷新与失效](../../v2/L0-运行时底座/9-CDN与边缘/9.4-预热、刷新与失效.md)

## 原理版：四种动作各回源几次

```bash
cd principle
go run .          # 四幕状态迁移
go run ./cost     # 刷新请求数与预热时长
go vet ./...
```

四幕固定输入：TTL=5 秒；A 先在源站 v1 时预热同一 URL、再切到 v2；B 先切到 v2 再预热；C 三把键预热后全部刷新；D 新 URL 预热后等到 TTL 过期。真实回显在 `raw/principle-local.txt`（本机 Go 1.27.1 / darwin arm64）与 `raw/principle-remote.txt`（远程 Go 1.24.5 / linux amd64），两端逐字一致：

```text
A 先预热后切源： MISS v1 → 源站改成 v2 后用户拿到 HIT v1 回源 1
B 先切源后预热： MISS v2
  两个用户：     HIT v2 HIT v2 回源 1
C 全站刷新后三人： MISS v2 MISS v2 MISS v2 ← 三把键各回源一次，回源 6
D 版本化+TTL到期： MISS v2 回源 2
```

数字只取决于代码里的固定步骤，不随机；「回源」计数是 `edge.pulls`，不是估算。

## 生产版：两个 Nginx 边缘节点 + 一个 Go 源站

镜像钉死 `nginx:1.27-alpine`，digest `sha256:65645c7bb6a0661892a8b03b89d0743208a18dd2f3f17a54ef4b76fb8e2f2a10`。两个 server 各用独立 `proxy_cache_path`，TTL 固定 2 秒；`/admin/` 绕过缓存。清缓存文件就是 URL 刷新的最小模拟：OSS Nginx 没有原生 purge API，真实 CDN 要换成厂商控制台或 API。

```bash
cd production
bash run.sh                     # 默认结束删除本次自建容器 luban194-edge
KEEP=1 bash run.sh              # 保留容器
PORT_A=19081 PORT_B=19082 KEEP=1 bash run.sh   # 端口被占用时换端口
```

四幕与真实回显（`raw/prod-local.txt`）：

1. 先预热新 URL 再切流：A/B 两个边缘各 MISS 一次，切流后用户 HIT，`origin_pulls=2`。
2. 先预热旧内容再切源：用户 `HIT body=v4`，源站已经是 v5，旧内容靠 TTL 或刷新才退场。
3. 同 URL 刷新只清一个节点：A `MISS body=v5`，B 同时 `HIT body=v4` —— 刷新接口成功不等于所有区域都更新。
4. 软刷新与可退：TTL 到期 + 源站 503 时返回 `STALE HTTP=200`；把源站改回 v4、清掉 edgeA 旧副本再预热，读到 `MISS body=v4`。

远程 Ubuntu 24.04.1 / Go 1.24.5 / Docker 29.10.2 上复跑了同一套生产脚本：端口 18081/18082 已被 9.2 实验占用，改用 19081/19082，容器 `luban194-edge` 保留未删。首轮会话超时中断在场景二，续跑回显在 `raw/prod-remote-continuation.txt`，场景三、四与本机结论一致。

## 浮动说明

- 生产版 `X-Cache-Status` 与回源次数在给定脚本里稳定；`Date`、容器 ID、`version`/`failing` 的时序取决于脚本执行到哪一步，正文只引用可复现的判据。
- 场景四的后台更新可能让「源站恢复后再读」落在 HIT 或 STALE，正文按实测写 STALE，并把「清旧副本 + 重新预热」作为确定可退路径。
- 远程未删除任何容器、镜像、目录或文件；本机脚本默认只删除自己在 `run.sh` 里创建、且同名的 `luban194-edge` 容器。
