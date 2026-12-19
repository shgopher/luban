# 64.3 模型服务与 A/B · 示例与真实回显

本目录是 [64.3 模型服务与 A/B](../../../v2/L4-组件与技术/64-机器学习系统/64.3-模型服务与AB.md) 配套的两层演示：

- **原理版**：一份不依赖任何服务的 Go 程序，用固定规则摆好的 5000 人 × 2 组数据，展示延迟转化如何让第 1/3 天的 A/B 结论与第 7 天完全相反，并把 0.30% 错误率护栏一起打印出来。
- **生产版**：用 Envoy 1.33.0（按权重 + header 切流量的代理）加两个用 Go 写的最小模型服务（v1 / v2），在远程 Ubuntu 的 Docker 容器里实跑 50/50 A/B、95/5 canary、定向 header、两条失败路径和 100% 回滚。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/delayed_feedback/main.go` | 原理版：固定规则的延迟转化演示，手算数字与程序输出逐项一致 |
| `prod/modelserver/main.go` | 生产版模型服务：从 `/models/<MODEL_NAME>.json` 加载权重，`/predict` 返回模型版本与分数，并记录请求日志 |
| `prod/loadgen/main.go` | 生产版压测/验证客户端：统计状态码、命中模型版本，并判断是否越过 0.30% 错误率护栏 |
| `prod/models/v1.json`、`v2.json` | 两个模型版本的模拟权重（`[0.03,0.02]` 与 `[0.04,0.01]`） |
| `prod/envoy-canary-95-5.yaml` | Envoy 配置：默认 95/5，带 `x-canary: true` 的请求强制进 v2 |
| `prod/envoy-ab-50-50.yaml` | Envoy 配置：默认 50/50，用于 A/B 分流 |
| `prod/envoy-rollback-100-0.yaml` | Envoy 回滚配置：去掉定向规则，100% 走 v1 |
| `prod/rollback.sh` | 一键回滚脚本：换 Envoy 配置并重启代理，不重新构建模型服务 |
| `run.sh` | 一键复现：原理版 + 编译 + 启动服务 + 全部验证路径，回显写入 `raw/` |
| `teardown.sh` | 退场：删本轮容器、网络和远程工作目录，并做残留检查 |
| `raw/principle-raw.txt` | 原理版在 `golang:1.27.1-bookworm` 容器里的真实回显 |
| `raw/prod-envoy.txt` | 生产版 Envoy + 双版本模型服务的真实回显 |
| `raw/teardown.txt` | 退场后的残留检查回显 |

## 怎么跑

只需要一台装了 Docker 的 Linux 机器（实测环境：Ubuntu 24.04.1 LTS，1 核 / 1968 MB 内存，无 GPU，Docker 29.10.2）。不需要本机装 Go，也不需要联网拉新镜像：用到的三个镜像都是钉死版本的已有镜像——`golang:1.27.1-bookworm`、`envoyproxy/envoy:v1.33.0`、`alpine:3.20`。

```bash
cd tools/examples/64.3-model-serving-ab
bash run.sh        # 原理版 + 生产版全流程，回显写入 raw/
bash teardown.sh   # 清理容器、网络和远程工作目录
```

- `run.sh` 只创建名字以 `luban643-` 开头的容器、网络 `luban643-net` 和临时目录 `/root/luban643`（在仓库根运行时会取脚本所在目录），不会碰机器上其它容器。
- `run.sh` 开头的 `chmod -R a+rX prod bin` 是为了让 Envoy 容器里的非 root 用户能读到挂载进去的 YAML 配置。
- 重新跑会跳过已有的 Go 编译产物 `bin/`；删掉 `bin/` 可强制重编。
- 所有输出直接写到 `raw/`，文章里引用的数字和报错都来自这些文件，可逐字对照。

## 实测结果速览（2026-12-18，远程 Ubuntu Docker）

- 原理版（`raw/principle-raw.txt`）：第 1 天 A 1.44% vs B 0.70%（lift −0.51，p=0.0003）；第 3 天 A 4.32% vs B 2.08%（lift −0.52，p=0.0000）；第 7 天 A 10.00% vs B 12.00%（lift +0.20，p=0.0014）；护栏 A 0.10% vs B 0.50%，B 越界。
- A/B 50/50（`raw/prod-envoy.txt`）：200 次请求 `v1:101 v2:99`，0 错误。
- Canary 95/5：1000 次默认请求 `v1:947 v2:53`；带 `x-canary: true` 的 20 次全落 `v2:20`；带 `x-canary: false` 的 20 次是 `v1:19 v2:1`（`false` 不命中精确匹配规则，走默认 95/5）。
- 失败路径一：`MODEL_NAME=v9` 启动即失败——`load model v9: open /models/v9.json: no such file or directory`，`exit_code=1`。
- 失败路径二：停掉 v2 容器后，200 次请求 `200:192 503:8`，错误率 4.00% 越过 0.30% 护栏，判定 `BREACH -> rollback`。
- 可退：执行回滚后 200 次请求全部 `200:200`、`v1:200`，错误率 0.00%；再带 `x-canary: true` 也是 `v1:20`。
- 退场（`raw/teardown.txt`）：`luban643-*` 容器、`luban643-net` 网络和远程工作目录都已删除，无残留。

## 说明与边界

- `modelserver` 用线性加权打分模拟模型服务，权重是手写 JSON，不是真实训练产物；它验证的是**流量切分、版本标识、失败与回滚**这条链路，不验证推理框架的批处理与 GPU 调度。
- `loadgen` 是顺序请求客户端，统计的是同一次运行里的状态码与命中版本；1 核机器上同时跑其它容器时延迟数字会抖动，所以文中只引用计数和错误率，不引用绝对耗时。
- Envoy 的加权路由按请求分流，不等于用户级 A/B 实验平台：要做到「同一用户始终在同一组」，还需要在入口按稳定的用户 ID 做哈希分桶并有曝光日志（做法见 [63.5 推荐效果评估与 A/B](../../../v2/L4-组件与技术/63-推荐系统/63.5-推荐效果评估与AB.md)）。
- 生产上 `x-canary` 这类内部灰度 header 必须在最外层网关切掉客户端自带的同名 header，否则用户可以自己把自己分进新模型。
- KServe、Seldon、Triton 需要 Kubernetes 或 GPU，本机只有 1 核 / 1.9 GB 且无 GPU，未作为已验证证据写入文章；Envoy 是这套思路里最轻的可运行代理。