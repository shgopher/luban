# 52.4 流水线设计与耗时优化 · 示例区

对应章节：[52.4 把 P95 从 40 分钟压回 21 分钟：排队、门禁、抖动](../../../v2/L5-工程效能/52-持续集成/52.4-流水线设计与耗时优化.md)。

两层演示：原理版用固定种子把门禁顺序、排队、抖动三组数字算到输出，手算能与程序逐项对齐；生产版是一份真实的 GitHub Actions workflow，用 actionlint 在远程 Docker 里做静态校验，再用固定失败用例演示门禁红灯与 report-only 降级。

## 跑法

```bash
# 原理版：纯标准库，固定 seed=42
cd tools/examples/52.4-pipeline-time && go run principle/main.go

# 生产版：用远程 Docker 的 actionlint 校验配置
cd tools/examples/52.4-pipeline-time/production
docker run --rm -v "$PWD":/work -w /work rhysd/actionlint:latest workflow.yml       # RC=0
docker run --rm -v "$PWD":/work -w /work rhysd/actionlint:latest workflow-broken.yml # RC=1

# 门禁失败与 report-only 降级（固定失败用例，不是真项目故障）
cd fixture && go test ./...
```

前置：Go 1.21+（实测本机 go1.27.1/darwin、远程 Ubuntu 24.04.1 go1.24.5）。生产版校验需要 Docker（实测远程 Docker 29.10.2，镜像 `rhysd/actionlint:latest` / 1.7.12）。

远程一键复跑（文件已放在 `/root/luban524-20261216/`，只创建过这个自建目录）：

```bash
ssh root@<host> 'cd /root/luban524-20261216 && go run principle/main.go'
ssh root@<host> 'cd /root/luban524-20261216/production && docker run --rm -v "$PWD":/work -w /work rhysd/actionlint:latest workflow.yml'
ssh root@<host> 'cd /root/luban524-20261216/production/fixture && go test ./...'
```

## 真实输出

原理版（本机 go1.27.1、远程原生 go1.24.5、远程容器 `alpine:3.20` 运行静态二进制三端逐字一致）：

```
== 门禁顺序：解析值（200 PR/天）==
lint 先跑    平均 17.14 分钟/PR  runner 机时 3428 分钟/天
build 先跑   平均 18.25 分钟/PR  runner 机时 3650 分钟/天
理论负载 λ×E[S]/8 = 0.89

== 队列：seed 42 单日 200 PR 样本 ==
runner       样本ρ   样本均值   平均等待      平均端到端     P95端到端      e2e分钟
8           0.91  17.38 分    5.4 分     22.8 分     40.0 分         10
10          0.72  17.38 分    0.8 分     18.1 分     26.1 分         10
12          0.60  17.38 分    0.2 分     17.6 分     21.5 分         10
14          0.52  17.38 分    0.0 分     17.4 分     21.5 分         10
8           0.70  13.51 分    0.8 分     14.3 分     21.3 分          5
e2e 10→5：平均端到端 -8.5 分，P95 -18.6 分（同 8 runner）

== 门禁顺序敏感度：lint 失败率变化 ==
lint 失败率    1%：先跑 lint 省 0.63 分钟/PR
lint 失败率    5%：先跑 lint 省 0.77 分钟/PR
lint 失败率   15%：先跑 lint 省 1.11 分钟/PR
lint 失败率   40%：先跑 lint 省 1.96 分钟/PR

== 抖动与取消（解析值）==
flake 0.1%×500: 39.4%  0.01%×500: 4.9%
随机红成本 1349 分钟/天，$324/月
取消 25% 过期构建省 857 分钟/天，$206/月
能到 e2e 的 PR 153 个/天；每 PR 全量 1530 分钟，冒烟+定时全量 466 分钟，夜间 2 次 20 分钟
```

生产版关键回显：

```
$ actionlint workflow.yml
RC=0

$ actionlint workflow-broken.yml
workflow-broken.yml:13:3: job "smoke" needs job "lintt" which does not exist in this workflow [job-needs]
RC=1

$ go test ./...
--- FAIL: TestGate (0.00s)
    app_test.go:7: 模拟：新门禁规则误杀了本来正常的路径
FAIL
RC=1
```

完整回显：`raw/local-principle.txt`、`raw/remote-native.txt`、`raw/remote-docker-production.txt`。

## 假设与浮动说明

- 200 PR/8 小时、三道门禁失败率 15%/10%/3%、步耗 1.5/4/6/10 分钟、单价 $0.008/runner 分钟都是示例假设，不是实测生产数据；改 `const` 区即可复算你的团队。
- 队列表里 8 台的 ρ=0.91 是 seed 42 单日样本的忙时占比，样本均值 17.38 分钟；理论负载 `λE[S]/60/8 ≈ 0.89`。两者不同是抽样抖动，不是公式错误。
- 样本 ρ 与等待时间随 seed 变化；固定 seed 42 是为了让正文、README、回显三处对齐。换 seed 后要同步重跑并更新正文。
- 生产版没有连真实 GitHub Actions：本机与远程都不跑托管 CI，校验边界是 actionlint 的语法/依赖检查与本地 Go 测试。真实平台的配额、并发限制和缓存命中率不在本示例覆盖范围内。
- 远程容器里直接 `go run` 的首次编译超过 300 秒上限，改为在远程原生 `go build` 出静态二进制，再用 `docker run --rm --network none -v ... alpine:3.20 ./principle-bin` 运行；输出与本机、远程原生逐字一致。未删除远程任何既有容器、镜像、文件或数据；只创建过 `/root/luban524-20261216/` 与 `--rm` 容器。
