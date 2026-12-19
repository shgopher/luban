# 63.5 推荐效果评估与 A/B 示例

对应章节：[63.5 推荐效果评估与AB](../../../v2/L4-组件与技术/63-推荐系统/63.5-推荐效果评估与AB.md)。

本目录替代旧的 `../63.5-srm/`（旧目录保留不动，正文已不再引用）；所有数字来自真实运行，原始回显在 `principle/raw.txt` 与 `production/raw/`。

## 目录

| 路径 | 内容 |
|---|---|
| `principle/main.go` | 原理版：只依赖 Go 标准库。算 NDCG@5 三种排序、四个相对提升的样本量与实验天数、2000 轮 A/A 仿真（固定样本 vs 每 10% 偷看一次） |
| `principle/raw.txt` | 原理版真实输出 |
| `production/Dockerfile` | 多阶段构建：`golang:1.27.1-bookworm` 编译 `abservice` 和 `loadgen` → `debian:12-slim`，以非 root 用户 `app` 运行 |
| `production/main.go` | 生产版 Go 服务：每秒从 Redis 热加载实验配置，FNV-1a(uid:salt)%10000 稳定分桶，`/decide`、`/metrics`、`/healthz` |
| `production/cmd/loadgen/main.go` | 压测工具：并发向 `/decide` 发 N 个不同 uid（默认 20000）并统计各组人数 |
| `production/prometheus/prometheus.yml` | Prometheus 抓取配置（scrape/eval 1s，抓 `ab-service:8080`） |
| `production/prometheus/alert.rules.yml` | 两条告警：`SRMTrafficMismatch`（χ²>10.828 且总曝光≥1000）、`ABConfigStale`（配置超过 3 秒未刷新成功） |
| `production/docker-compose.yml` | 三个服务：`redis:7.4.12-alpine`（host 36379）、`ab-service`（host 38080）、`prom/prometheus:v2.55.1`（host 39090） |
| `production/raw/*.out` | 生产版各场景真实回显：`compose-up`、`decide-stable`、`loadgen-normal`、`metrics-normal`、`srm`、`redis-down`、`redis-cold`、`redis-up`、`kill-switch`、`cleanup`、`promtool`，以及环境信息 `env.txt` |

## 真实环境

- 主机：远程 Ubuntu 24.04.1 LTS，Docker 29.10.2，Docker Compose v5.8.1，1 核 1.9 GiB，`go version go1.27.1 linux/amd64`
- 原理版：`golang:1.27.1-bookworm` 容器内 `GO111MODULE=off go run main.go`
- 生产版：`redis:7.4.12-alpine`（镜像启动日志确认 `Redis version=7.4.12`）、`ab-service`（`production-ab-service:latest`，Go 1.27.1 编译）、`prom/prometheus:v2.55.1`
- 所有端口只绑 `127.0.0.1`，测试完成已 `docker compose down --remove-orphans` 并删除远程工作目录

## 跑法

### 原理版

```bash
cd principle
go run main.go
# 或者只依赖 Docker：
docker run --rm -v "$PWD:/app" -w /app golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'
```

### 生产版

```bash
cd production

# 1. 启动（首次会构建镜像；建议保持 prometheus/*.yml 为 644，否则容器内非 root 进程读不到挂载文件）
chmod 644 prometheus/*.yml
docker compose up -d --build
docker compose ps

# 2. 写入初始配置（split 50:50）
docker compose exec -T redis redis-cli SET ab:exp:63.5 \
  '{"id":"reco-rank-v2","salt":"20261218","traffic_pct":10,"split_pct":50,"enabled":true}'

# 3. 验1 正常分流：同 uid 稳定 + 2 万请求约 1000:1000，无告警
curl -s 'http://127.0.0.1:38080/decide?uid=u000042'
docker compose exec -T ab-service loadgen -url http://127.0.0.1:8080 -n 20000 -concurrency 50
curl -s http://127.0.0.1:38080/metrics
curl -s 'http://127.0.0.1:39090/api/v1/query?query=ALERTS'

# 4. 验2 SRM：split_pct 改 40，约 800:1200，χ²≈74，告警 firing
docker compose exec -T redis redis-cli SET ab:exp:63.5 \
  '{"id":"reco-rank-v2","salt":"20261218","traffic_pct":10,"split_pct":40,"enabled":true}'
sleep 2
docker compose exec -T ab-service loadgen -url http://127.0.0.1:8080 -n 20000 -concurrency 50
curl -s 'http://127.0.0.1:39090/api/v1/query?query=ALERTS'

# 5. 验3 Redis 故障：缓存兜底（cached=true）+ ABConfigStale 告警；冷启动退回 baseline
docker compose stop redis
sleep 5
docker compose logs --tail=5 ab-service
curl -s 'http://127.0.0.1:38080/decide?uid=u000004'
curl -s http://127.0.0.1:39090/api/v1/query?query=ALERTS
docker compose restart ab-service
sleep 3
curl -s 'http://127.0.0.1:38080/decide?uid=u000004'
# 恢复：本演示 redis 关闭了持久化，重启后必须重新 SET 配置
docker compose start redis
sleep 2
docker compose exec -T redis redis-cli SET ab:exp:63.5 \
  '{"id":"reco-rank-v2","salt":"20261218","traffic_pct":10,"split_pct":50,"enabled":true}'
sleep 2
curl -s 'http://127.0.0.1:38080/decide?uid=u000004'
curl -s 'http://127.0.0.1:39090/api/v1/query?query=ALERTS'

# 6. 退：kill switch，enabled=false 后所有人回到 baseline + kill_switch
docker compose exec -T redis redis-cli SET ab:exp:63.5 \
  '{"id":"reco-rank-v2","salt":"20261218","traffic_pct":10,"split_pct":50,"enabled":false}'
sleep 2
curl -s 'http://127.0.0.1:38080/decide?uid=u000004'

# 7. 清场（不删基础镜像，便于其他任务复用）
docker compose down --remove-orphans
```

校验 Prometheus 配置与规则：

```bash
chmod 644 prometheus/*.yml
docker run --rm --entrypoint promtool -v "$PWD/prometheus:/etc/prometheus:ro" \
  prom/prometheus:v2.55.1 check config /etc/prometheus/prometheus.yml
docker run --rm --entrypoint promtool -v "$PWD/prometheus:/etc/prometheus:ro" \
  prom/prometheus:v2.55.1 check rules /etc/prometheus/alert.rules.yml
# 输出：SUCCESS: 1 rule files found / SUCCESS: 2 rules found
```

## 关键真实结果

- 原理版 NDCG@5：理想 1.000、次优 0.861、糟糕 0.582（与手算 6.149/7.141、4.153/7.141 一致）
- 样本量（基线 CTR 2%，每组）：1% 提升 7,720,824 人；5% 提升 314,847 人；10% 提升 80,587 人；20% 提升 21,082 人
- A/A 仿真（2000 轮，seed 7）：固定样本假阳性 5.1%；每 10% 偷看一次且显著就停 17.6%（3.5 倍）
- 正常分流：`requests=20000 ok=20000 fail=0`，control 991 / treatment 997 / baseline 18012；χ²≈0.018，`ALERTS` 为空；`ab_config_errors_total=0`、`ab_fallback_total=0`、`ab_config_reloads_total=1`
- SRM：split_pct=40 时 control 1186 / treatment 802，χ²≈74.14，`SRMTrafficMismatch` 状态 `firing`、级别 `page`
- Redis 故障：日志 `config refresh failed ... (cached=true)`，`/decide` 结论不变，`ab_fallback_total=0`，`ab_config_errors_total=14`，`last_success` 停走，`ABConfigStale` firing（表达式 9.7 秒 > 3 秒）；冷启动时 `baseline` + `config_unavailable`，`ab_fallback_total=1`
- 恢复后（重新写入 split 50 配置）：`u000004` 回到 treatment，`ALERTS` 清空
- kill switch：`enabled=false` 后 `u000004`、`u000006` 桶号不变但 `variation=baseline`、`reason=kill_switch`，`ab_config_reloads_total=2`
- 清场：`docker compose down --remove-orphans` 删除三容器与网络；远程目录删除后 `ls` 报不存在，`docker ps` 无 `production-`/`635` 残留

## 浮动说明

- 正常分流的 991:997、SRM 场景的 1186:802 由固定 uid 集合 `u000000`–`u019999` 和固定 salt `20261218` 决定，同版本代码可复现；不同 uid 或不同 salt 的具体计数会变，但 SRM 的 χ² 量级（约 74）不变。
- SRM 公式里分母用 `+1` 避免 0 除，和手算 `(a-b)^2/(a+b)` 在小样本上差一点点；`alert.rules.yml` 还加了 `总曝光≥1000` 门限，避免配置重置后的冷启动误报。
- `prometheus/alert.rules.yml` 的规则和配置已用 `prom/prometheus:v2.55.1` 的 `promtool` 校验，原始输出见 `production/raw/promtool.out`。
- 本演示 Redis 用 `--save "" --appendonly no` 关闭持久化，所以 `docker compose stop/start redis` 后 key 会丢；正文把这一点作为真实恢复路径写出来了，生产环境应开启 AOF/RDB 或把配置放在有持久化的配置中心。
- 远程主机 1 核且被其他任务占满时首次镜像构建较慢（约十几分钟），构建成功后各验证步骤均在秒级完成；验证后已清理本任务容器、网络和上传目录，未动其他任务的容器与基础镜像。