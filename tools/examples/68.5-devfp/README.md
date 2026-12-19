# 68.5-devfp：设备指纹相似度与“同设备多账号”判定

[68.5 设备指纹](../../../v2/L4-组件与技术/68-风控/68.5-设备指纹.md) 的配套代码。分两层：

- `principle/`：原理版，纯 Go 标准库，4 台设备、6 对 Jaccard 相似度 + 并查集连通分量。
- `prod/`：生产版，真实 Redis 7.4.12（容器 `redis:7.4.12-alpine`）+ Lua 原子脚本，跑通“同一指纹 10 分钟内 4 个账号送灰名单”、3 条失败路径与退路。

## 前置

本机有 Docker，且已有（或能拉取）`golang:1.27.1-bookworm` 与 `redis:7.4.12-alpine` 两个镜像。

## 一条命令全跑

```bash
cd tools/examples/68.5-devfp
bash run.sh
```

`run.sh` 先以 `--network none` 跑原理版，再跑 `prod/deploy_check.sh`；生产版创建的容器 `luban685-redis` / `luban685-ephemeral` 与数据卷 `luban685-data` 在结束时删除（`prod/teardown.sh` 可单独清理）。

## 真实输出（远程 Ubuntu Docker 29.10.2 + go1.27.1 + Redis 7.4.12）

原理版（`raw/01-principle-docker.txt`）：

```text
d1 vs d2 = 0.83 连边
d1 vs d3 = 0.25 不连边
d1 vs d4 = 0.50 不连边
d2 vs d3 = 0.22 不连边
d2 vs d4 = 0.67 连边
d3 vs d4 = 0.29 不连边
簇1：d1 d2 d4
簇2：d3
```

生产版（`raw/02-prod-redis.txt`）关键几行：

```text
action=pass n=1 accounts=[u1] drift=none
action=pass n=2 accounts=[u1,u2] drift=none
action=pass n=3 accounts=[u1,u2,u3] drift=none
action=gray n=4 accounts=[u1,u2,u3,u4] drift=none
窗口滑到 T0+15 分钟（10 分钟前的 4 条记录都过期了）：
action=pass n=1 accounts=[u1] drift=none
...
action=would_gray n=4 accounts=[u1,u2,u3,u4] drift=none
...
action=pass n=1 accounts=[u1] drift=fp:9f2c->fp:77aa
重启前 ZCARD=3
重启后 ZCARD=0
luban685 containers: 0
luban685 volumes: 0
```

完整回显见 `raw/00-env.txt`、`raw/01-principle-docker.txt`、`raw/02-prod-redis.txt`、`raw/03-cleanup-remote.txt`。

## 复现说明

- 时间戳用固定起点 `T0=1700000000000` 毫秒，保证每次判定结果一致；生产里传 `time.Now().UnixMilli()`。
- 窗口 10 分钟（`600000` 毫秒）、阈值 3 个账号，可在 `prod/deploy_check.sh` 顶部改。
- `TTL` 每次记录刷新为 `窗口秒数 + 60`，实测读到 `659`（另一次 660），是脚本运行耗去约 1 秒后的剩余值。