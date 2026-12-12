# 35.4-detector：固定超时 vs φ 累积故障检测器

[35.4 故障检测：心跳、φ 值](../../../v2/L3-质量属性/35-可用性/35.4-故障检测.md) 的配套代码。分两层：

- **原理版**：`main.go`，纯 Go 标准库，手算 φ、固定超时对照、分级阈值；
- **生产版**：`production/`，Go 1.27.1 `net/http` 服务 + Docker 1s 健康检查 + K8s 探针配置草案。

## 原理版

```bash
cd tools/examples/35.4-detector
go run .
```

输出节选：

```text
== ① 手算一遍 φ（抖动小的链路，沉默 1.5s）==
μ = 1.000s，σ = 0.137s（n=10，样本标准差用 n-1）
已等待 t = 1.5s
z = (t - μ) / σ = (1.5 - 1.000) / 0.137 = 3.64
P(间隔 > t) = Q(3.64) = 1.37e-04
φ = -log10(1.37e-04) = 3.86

== ② φ=3 与固定超时 3s：谁先动手 ==
链路       均值       标准差      φ=3 触发         固定 3s 触发
抖动小      1.000    0.137    1.42           3.00
抖动大      1.000    0.524    2.62           3.00

== ③ 误判率：固定超时是网络的函数，φ 是常量的函数 ==
链路       固定3s: P        固定3s: 次/小时     φ=3: P     φ=3: 次/小时  φ=3 检出
抖动小      <1e-12         <1e-9          1e-03      3.60       1.42
抖动大      6.84e-05       0.25           1e-03      3.60       2.62

== ④ 分级阈值：动作越重，等得越久 ==
φ      抖动小(s)       抖动大(s)       名义误判/小时        这个量级能做什么
1      1.18         1.67         360            只够记录、人工排查
3      1.42         2.62         3.6            告警、进观察名单
8      1.77         3.94         3.6e-05        摘流量、摘连接
12     1.97         4.69         3.6e-09        切主候选（还要 fencing）
```

两组心跳间隔是合成的：均值都是 1.000s，一组标准差 0.137s（±15% 抖动），另一组 0.524s（±50% 抖动）。它们不模拟任何真实链路，只用来演示同一套公式在两种抖动下的行为差异。

绘图脚本 `../../../v2/L3-质量属性/35-可用性/assets/35.4/make-figures.py` 用的交叉时刻（1.18 / 1.42 / 1.77 与 1.67 / 2.62 / 3.94，以及 φ=12 的 1.97 / 4.69）就来自 `go run .` 的第 ④ 段输出，正文、图、输出三处一致。原始输出在 `raw.txt`。

## 生产版

```bash
cd tools/examples/35.4-detector/production
docker build -t luban354-probe:1.0 .
docker run -d --rm --name luban354-ok -p 18054:18054 luban354-probe:1.0
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18054/readyz
curl -s http://127.0.0.1:18054/phi
docker inspect --format '{{.State.Health.Status}}' luban354-ok
docker stop luban354-ok
```

三条失败路径（环境变量注入，无需改代码）：

```bash
# ① 依赖挂掉：readiness 503，liveness 仍 200
docker run -d --rm --name luban354-ready -e READY_FAIL=1 -p 18055:18054 luban354-probe:1.0

# ② 进程假死：liveness 500；把 Docker 健康检查改盯 /livez 才看得见
docker run -d --rm --name luban354-live -e LIVE_FAIL=1 -e HEALTHCHECK_PATH=/livez -p 18056:18054 luban354-probe:1.0

# ③ 第一次心跳晚 1.2s：φ 越过 3 时 readiness 503，liveness 一直 200
docker run -d --rm --name luban354-stall -e STALL_MS=1200 -p 18057:18054 luban354-probe:1.0
```

回退：停掉带注入变量的容器，重新启动默认参数即可恢复 200 / healthy；K8s 用 `kubectl rollout undo deployment/luban354-demo` 回到上一版清单。

`k8s.yaml` 给出三探针配置；本机没有集群，`kubectl apply --dry-run=client` 仍要连 API Server，因此**未验证 Pod 重启行为**，只做了 YAML 语法检查。Docker 场景的真实回显在 `production/raw-production.txt`。φ 值随采样时刻浮动，回显里的 `wait_s`、`mean_s`、`std_s` 每次不同；阈值判断的 200/503 与 φ 越线时刻则以本次回显为准。
