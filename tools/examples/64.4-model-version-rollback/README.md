# 64.4 模型版本与回滚 · 示例与真实回显

本目录是 [64.4 模型版本与回滚](../../../v2/L4-组件与技术/64-机器学习系统/64.4-模型版本与回滚.md) 配套的两层演示：**原理版**用一段不依赖任何服务的 Go 程序演示不可变版本、金丝雀分流与别名回滚；**生产版**用真实组件 MLflow 3.18.2（`mlflow-skinny`）在远程 Ubuntu 的 Docker 容器里完成版本注册、别名切换、两条失败路径、误发布与回滚，并保存真实输出。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/main.go` | 原理版：不可变 Version + `stable`/`canary` 指针，金丝雀 10%、全量、回滚 |
| `prod/Dockerfile` | 钉死版本：`python:3.11-slim` + `mlflow-skinny==3.18.2` + `scikit-learn==1.5.2` + `pandas==2.2.3` + `skops==0.12.0` |
| `prod/mlflow_registry.py` | 生产版：训练并注册 v1/v2/v3，设别名，演示两条失败路径，模拟误发布到 v3 |
| `prod/rollback.py` | 可退命令：把模型别名切到指定版本并打印切换耗时 |
| `prod/check_alias.py` | 回滚后校验：按别名加载模型并输出预测概率 |
| `run.sh` | 一键复现：Go 原理版 + 构建镜像 + MLflow 注册 / 回滚 / 校验，回显写入 `raw/` |
| `teardown.sh` | 退场：删 `luban644-*` 容器、镜像 `luban644-py:1.0` 与临时工作目录，并确认无残留 |
| `raw/principle-raw.txt` | 远程 Docker 中 `golang:1.27.1-bookworm` 的原理版真实回显 |
| `raw/prod-mlflow.txt` | 远程 Docker 中 MLflow 注册、失败路径、误发布、回滚与校验的真实回显 |
| `raw/env.txt` | 远程验证环境信息（Ubuntu 24.04.1、Docker 29.10.2、1 核 1.9GB） |
| `raw/teardown.txt` | 退场后的残留检查回显 |

## 怎么跑

只需要一台装了 Docker 的 Linux 机器（实测环境：Ubuntu 24.04.1，Docker 29.10.2，1 核 / 1.9 GB 内存，无 GPU）。Go 跑在 `golang:1.27.1-bookworm` 容器里，Python 跑在 `python:3.11-slim` 容器里；本机不需要装 Go、Python、MLflow。

```bash
cd tools/examples/64.4-model-version-rollback
WORK=/tmp/luban644-work ./run.sh        # 原理版 + 生产版全流程，回显写入 raw/
WORK=/tmp/luban644-work ./teardown.sh   # 收尾：删容器、删镜像、删工作目录
```

- `run.sh` 只创建名字以 `luban644-` 开头的容器和镜像 `luban644-py:1.0`，不会碰机器上其它容器。
- 所有输出直接写到 `raw/`，文章引用的数字和报错都来自这些文件，可逐字对照。

## 实测结果速览（2026-12-18，远程 Ubuntu Docker）

- 原理版：v1/v2/v3 错误率 3%/1%/20%；金丝雀 10% 2000 次请求错误 51（2.55%）；全量 v3 错误 425（21.25%）；回滚 v2 500 次请求错误 4（0.80%）。
- MLflow：v1/v2/v3 的 AUC 为 0.6923 / 0.8985 / 0.1612，数据快照均为 `8f47bd02a0fb`；`stable -> version 2`、`canary -> version 3`；v2 制品目录 sha256 在别名切换前后均为 `0bc41e247c04`。
- 失败路径：`churn@prod` 报 `Registered model alias prod not found.`；请求少 `clicks` 报 `Model is missing inputs ['clicks'].`。
- 回滚：误发布 `stable -> version 3` 后预测从 `[1]` 变成 `[0]`；`rollback.py churn stable 2` 切换+读回 25.80 ms；回滚后校验解析到 version 2，预测概率 1.0000。
- 退场：`raw/teardown.txt` 显示剩余 `luban644` 容器与镜像均为 0，临时工作目录已删除。

## 说明与边界

- 数据由固定种子生成，特征只有 `age`、`clicks` 两列；v3 故意翻转标签模拟坏模型，用来演示「坏模型也能被注册，必须有指标门槛」。
- 示例使用 MLflow 文件后端并设置 `MLFLOW_ALLOW_FILE_STORE=true`，只适合单机演示；生产上应使用 `mlflow server` + 数据库 + 对象存储。
- MLflow 模型注册表只负责版本与别名账本，不负责按比例分流和 GPU 推理；流量切分由 KServe / Seldon 或服务层负责。
- 所有临时数据都在 `$WORK`（默认 `/tmp/luban644-work`）和 `luban644-*` 容器/镜像里，`teardown.sh` 一次删干净。