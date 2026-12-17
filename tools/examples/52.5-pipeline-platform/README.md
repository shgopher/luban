# 52.5 流水线平台十大特征：示例区

对应节：[52.5 流水线平台：现代流水线的十个特征](../../../v2/L5-工程效能/52-持续集成/52.5-流水线平台十大特征.md)。

按用户优先级验证：远程服务器 → 远程 Docker → 本地。本轮两层都在远程服务器的 `golang:1.24.5-alpine` 容器里跑通（Docker 29.10.2，`--network none`，容器 `--rm`），本机 go1.27.1 与远程原生 go1.24.5 逐字一致。远程只建 `/root/luban525-20261216/`，未删任何既有内容。

## 原理版：规则与结果分离的门禁求值器

`principle/main.go`：输入 `rules.json`（可热改的规则）+ `report.json`（子系统上报的结果），输出逐条 PASS / FAIL / WARN / MISS / CONF 和汇总，退出码 0 放行 / 1 阻断 / 2 配置错误。

```bash
cd principle
GO111MODULE=off go run main.go rules-strict.json report.json     # 1 条失败 → exit 1
GO111MODULE=off go run main.go rules-relaxed.json report.json    # 全过 → exit 0
GO111MODULE=off go run main.go rules-warn-miss.json report.json  # WARN + MISS → exit 1
```

固定输入：覆盖率 47.3、blocker 0、diff 覆盖率 91.2，只改规则文件。真实回显见 `raw/principle-remote-docker.txt`。浮动说明：无随机数、无时间依赖，三端逐字一致。

## 生产版：一条 CI job 把指标接进门禁

`production/` 是一个自包含的 Go 模块：`app/` 里有 3 个函数、1 个测试，`gate.go` 是同一个求值器，`ci-job.sh` 是 CI job 的三步动作。

```bash
cd production
sh ci-job.sh rules.json                    # A 严格规则：覆盖率 35.7 < 50 → 阻断，exit 1
sh ci-job.sh rules-relaxed.json            # B 放宽到 30 并转 warn → 放行，exit 0
sh ci-job.sh rules.json --skip-metrics     # C 不报 sonar.blocker → MISS 阻断，exit 1
SKIP_GATE=1 sh ci-job.sh rules.json        # D 任务级可退 → 跳过门禁，exit 0
```

`go test` 实测覆盖率 35.7%（3 个函数只测了 1 个），不是编的数字。真实回显见 `raw/production-remote-docker.txt`。浮动说明：`go test` 耗时每次会变；覆盖率 35.7%、退出码 1/0/1/0 稳定。

| 文件 | 证明什么 |
|---|---|
| `principle/main.go` + 三份 rules | 只改规则不改代码，同三组输入走出三种结果 |
| `production/ci-job.sh` | 产出指标 → 合成 report.json → 跑门禁的完整闭环 |
| `production/app/` | 真实 `go test -cover` 产出 35.7%（不是写死的数） |
| `raw/principle-remote-docker.txt` | 原理版远程 Docker 三场景真实回显 |
| `raw/production-remote-docker.txt` | 生产版四场景真实回显（阻断 / 放行 / MISS / 可退） |

## 约定

- 每个场景都是 `--rm` 容器，跑完即删；不碰远程既有容器、镜像、文件。
- `cover.out`、`report.json`、`gate` 二进制是演示产物，不入库。
- 版本号钉死：Go 1.24.5（`golang:1.24.5-alpine`）；远程原生 go1.24.5；本机 go1.27.1。
