# 64.1-feature-platform：特征平台的原理版与生产版

对应节：[64.1 特征平台](../../../v2/L4-组件与技术/64-机器学习系统/64.1-特征平台.md)。

两件交付物：

- **原理版** `principle/main.go`（纯 Go 标准库，`GO111MODULE=off go run main.go`）：
  5 个用户、9 条带 `EventDay`（事件时间）和 `AvailDay`（可用时点）的等级记录，演示三种拼法——
  - `latest`（不看时间）：3/5 穿越（60%）；
  - `eventCut`（只截事件时间 `<=100`）：1/5 穿越（20%），u1 在第 90 天的 `gold` 第 105 天才产出，仍是未来值；
  - `asOf`（事件时间与可用时点都截断）：0/5 穿越；
  - 在线 `serving_time=第 110 天`：离线按同一时刻重放 5/5 一致；拿 100 天的训练值跨时刻比 110 天的线上值 4/5 一致（u1 随时间推进从 basic 变 gold，不是穿越）。
- **生产版** `prod/`：Feast 0.40.0 + Redis 7.4.12（Docker `redis:7.4.12-alpine`），真实跑：
  - 可抄：`feature_repo/features.py`（两个 FeatureView：可用时点轴 `user_level` 与事件时间轴对照 `user_level_by_event`）、`feature_repo/feature_store.yaml`、`scripts/prepare_data.py`；
  - 可验：离线历史拼接 `label_time=2026-10-28`，`user_level` 给出 `u1 basic(1)`，`user_level_by_event` 给出 `u1 gold(3)`（1/5 把未来才产出的行拼进来）；物化到 2026-11-07 后在线读 5 个用户与离线同刻重放 0/5 不一致；Redis `DBSIZE=4`、key TTL `3600` 秒；
  - 失败路径 A（同步滞后）：serving 推进到 2026-12-17，只跑离线不跑在线同步 → 回放不一致 2/5（u3 none、u5 gold 旧值，各 40%），`materialize-incremental` 后 0/5；
  - 失败路径 B（key 过期）：把 u2 的在线 key `EXPIRE 1` 等 2 秒 → 在线读 `none`，服务降级 `level=unknown level_rank=0 reason=missing_online_feature`；重新物化后恢复 `platinum(4)`，回放 0/5；
  - 可退（坏批次回滚）：坏批次把 u4 改成 `basic(1)` 并物化 → 对照上一版好快照不一致 1/5；直接恢复旧快照再物化**没退回**（Feast 跳过事件时间不新于在线值的行，u4 仍是 `basic(1)`）；删掉 u4 在线 key 再物化 → `u4 = gold(3)`，不一致 0/5。

## 验证环境

- 远程 Ubuntu 24.04.1 LTS（`Linux 6.8.0-48-generic x86_64`，1 核 1968 MB）+ Docker 29.10.2（用户提供的 `189.24.91.75`）。
- 原理版：`golang:1.27.1-bookworm`，`gofmt -l .` 无输出、`go vet` 通过。
- 生产版：`python:3.11-slim` + 自建 venv（`feast==0.40.0`、`pandas==2.3.3`、`pyarrow==17.0.0`、`numpy==1.26.4`、`redis`）+ `redis:7.4.12-alpine`（`redis_version:7.4.12`）。
- 远程只创建了 `luban641-redis`、网络 `luban641-net` 与目录 `/root/luban641-20261218`，验证后已清理（见 `raw/02-cleanup-remote.txt`），未动远程既有容器。

## 原理版跑法

```bash
cd principle
docker run --rm --network none -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

真实输出见 [`raw/00-principle-remote.txt`](raw/00-principle-remote.txt)。

## 生产版跑法

```bash
# 宿主机上准备 venv（Feast 0.40.0 需要 pyarrow<18 搭配 numpy 1.26）
docker run --rm -v "$PWD/venv":/work -w /work python:3.11-slim bash -c \
  'python3 -m venv /work && /work/bin/pip -q install feast==0.40.0 redis pandas "pyarrow==17.0.0" "numpy==1.26.4"'
# 把 venv 里的 feast 启动脚本解释器改成容器内的挂载路径
sed -i '1s|^.*#!.*|#!/venv/bin/python|' venv/bin/feast

FEAST_VENV_HOST=$PWD/venv bash scripts/run.sh
```

`scripts/run.sh` 会启动 Redis 容器、生成离线 Parquet、`feast apply`、跑 `scripts/demo.py`（历史拼接 → 物化 → 在线读 → 两条失败路径 → 回滚）并打印 Redis 现场。完整回显见 [`raw/01-prod-remote.txt`](raw/01-prod-remote.txt)。

## 关键回显摘要

```text
=== 离线历史拼接：label_time = 2026-10-28 ===
user_level(可用时点轴)  user_level_by_event(事件时间轴)
u1   basic(1)          gold(3)      ← 迟到行（事件 day90、产出 day105）被错误拼入
u2   platinum(4)       platinum(4)
u3   none              none
u4   gold(3)           gold(3)
u5   gold(3)           gold(3)

=== 物化后在线读（截至 2026-11-07）===
Redis DBSIZE = 4，key TTL 范围 = [3600, 3600] 秒
离线同刻重放 vs 在线：不一致 0/5

=== 失败路径 A：同步滞后（serving 到 2026-12-17）===
u3 offline=basic(1) online=none   u5 offline=platinum(4) online=gold(3) → 不一致 2/5
materialize-incremental 后 → 不一致 0/5

=== 失败路径 B：u2 key 过期 ===
u2 在线值 = none → 降级 level=unknown level_rank=0 reason=missing_online_feature
重新物化后 u2 = platinum(4)，不一致 0/5

=== 可退：坏批次 ===
坏批次 u4 gold(3) → basic(1)，对照好快照不一致 1/5
直接恢复旧快照再物化：u4 仍 basic(1)（Feast 跳过不更新）
删 u4 在线 key 再物化：u4 = gold(3)，不一致 0/5
```