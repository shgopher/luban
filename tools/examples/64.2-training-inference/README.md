# 64.2 训练与推理架构 · 示例与真实回显

本目录是 [64.2 训练与推理架构](../../../v2/L4-组件与技术/64-机器学习系统/64.2-训练与推理架构.md) 配套的两层演示：**原理版**用三段不依赖任何服务的 Go 程序演示可复现训练、批处理容量与尾延迟、训练/服务偏斜；**生产版**用真实组件 MLflow 3.18.2（实验跟踪与模型注册）和 BentoML 1.4.40（动态批处理推理服务）在远程 Ubuntu 的 Docker 容器里跑通，并包含失败路径、回滚与退场。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/repro/main.go` | 原理版一：固定种子/顺序 vs 打乱顺序，训练结果如何变化 |
| `principle/batch/main.go` | 原理版二：批大小 → 容量、利用率、排队与 p99 的解析模型 |
| `principle/skew/main.go` | 原理版三：离线补均值 30 vs 线上误补 0，判定翻转 40% |
| `prod/Dockerfile` | 钉死版本：`python:3.11-slim` + `bentoml==1.4.40` + `scikit-learn==1.5.2` + `mlflow-skinny==3.18.2` |
| `prod/mlflow_train.py` | 生产版一：生成固定数据快照，记录 3 个 run，注册模型版本与别名回滚 |
| `prod/service.py` | 生产版二：BentoML 服务，`batchable=True` 动态批处理，权重按 `MODEL_TAG` 加载 |
| `prod/bench.py` | 并发压测客户端，输出状态码分布与 p50/p95/p99 |
| `prod/models/v1.json`、`v2.json` | 两个版本的模拟权重（v1 `[0.03,0.02]`，v2 `[0.04,0.01]`） |
| `run.sh` | 一键复现：Go 原理版 + 构建镜像 + MLflow + BentoML 全部路径，回显写入 `raw/` |
| `teardown.sh` | 退场：删 `luban642-*` 容器、删镜像、删临时工作目录，并确认无残留 |
| `raw/principle-raw.txt` | 三段 Go 程序在 `golang:1.27.1-bookworm` 容器里的真实回显 |
| `raw/prod-mlflow.txt` | MLflow 训练与注册表/别名回滚的真实回显 |
| `raw/prod-bentoml.txt` | BentoML 单请求、压测、批大小日志、三条失败路径、版本回滚的真实回显 |
| `raw/teardown.txt` | 退场后的残留检查回显 |

## 怎么跑

只需要一台装了 Docker 的 Linux 机器（实测环境：Ubuntu 24.04.1，Docker 29.10.2，1 核 / 1.9 GB 内存；Go 跑在 `golang:1.27.1-bookworm` 容器里，Python 跑在 `python:3.11-slim`（Python 3.11.18）容器里）。**不需要显卡**，也不需要本机装 Go / Python / MLflow / BentoML。

```bash
cd tools/examples/64.2-training-inference
WORK=/tmp/luban642-work ./run.sh        # 原理版 + 生产版全流程，结果同时写入 raw/
WORK=/tmp/luban642-work ./teardown.sh   # 收尾：删容器、删镜像、删工作目录
```

- `run.sh` 只创建名字以 `luban642-` 开头的容器和镜像 `luban642-py:1.0`，不会碰机器上其它容器。
- 跑 `run.sh` 前会先清理上一轮遗留的 `luban642-*` 容器，避免端口占用。
- 所有输出直接写到 `raw/`，文章里引用的数字和报错都来自这些文件，可逐字对照。

## 实测结果速览（2026-12-18，远程 Ubuntu Docker）

- 原理版回显：`raw/principle-raw.txt`（batch 32 的 p99 估算 129.2ms；同种子两次 `w=2.3920` 完全一致；偏斜 2/5=40% 翻转）。
- MLflow：`seed=42` 两次 AUC 都是 `0.6406`，`seed=7` 为 `0.7318`；`alias champion` 从 version 2 切回 version 1（`raw/prod-mlflow.txt`）。
- BentoML：开批处理并发 16 时 p99 257.4ms，关批处理 p99 604.9ms；三条失败路径（输入少一列 500、`MAX_LATENCY_MS=20` 导致 503 过载、`MODEL_TAG=v9` 启动失败）与 v2→v1 回滚（1.1→0.95）见 `raw/prod-bentoml.txt`。
- 退场：`raw/teardown.txt` 显示剩余 `luban642` 容器与镜像均为空。

## 说明与边界

- BentoML 的模型打分用 `time.sleep(0.020 + 0.0001*n)` 模拟固定开销与边际开销，目的是让批是否凑起来能从延迟上观察到；权重是手写 JSON，不是真实训练产物。
- 实测机器是 1 核且同时跑着别的实验容器，压测数字会有抖动，所以文章引用的是同一次 `run.sh` 的分位数与状态码，不追求跨次绝对一致。
- 生产上 MLflow 应使用 `mlflow server` 加数据库后端；示例用文件后端并设置 `MLFLOW_ALLOW_FILE_STORE=true`，只适合单机演示。
- 远程机器学习场景下 NVIDIA Triton、KServe、vLLM 是常见替代；它们需要 GPU 或 Kubernetes，远程验证机（1 核 1.9GB、无 GPU）跑不动，所以未作为已验证证据写入文章。
- 所有临时数据都在 `$WORK`（默认 `/tmp/luban642-work`）和 `luban642-*` 容器/镜像里，`teardown.sh` 一次删干净。