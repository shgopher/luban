# 64.7 Transformer 与大模型推理 · 示例与真实回显

本目录是 [64.7 Transformer 与大模型推理](../../../v2/L4-组件与技术/64-机器学习系统/64.7-Transformer与大模型推理.md) 配套的两层演示：

- **原理版**：两段不依赖任何服务的 Go 程序——`principle/attention/main.go` 手算 4 token 的因果自注意力，`principle/kvcache/main.go` 算 KV Cache 显存账与 decode 带宽下界。
- **生产版**：在远程 Ubuntu 的 Docker 里跑真实推理服务 **llama.cpp server v1.2.0**（`ghcr.io/ggml-org/llama.cpp:server-v1.2.0`，CPU 单线程，模型 Qwen2.5-0.5B-Instruct Q4_K_M），实测 prefill/decode 两阶段、前缀缓存命中、上下文超限、模型缺失、错误配置回滚与退场。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/attention/main.go` | 原理版一：4 个 token、4 维向量，带因果掩码与 softmax 的自注意力 |
| `principle/kvcache/main.go` | 原理版二：7B/70B/70B-GQA 的 KV Cache 显存和 decode 单 token 时间下界 |
| `prod/client/main.go` | 生产版客户端：调用 `/v1/chat/completions`，打印状态码、内容与 timings |
| `run.sh` | 一键复现：原理版 + 拉模型 + 启 llama-server + 冷/热请求 + 失败路径 + 回滚 |
| `teardown.sh` | 退场：删 `luban647-*` 容器、删 llama.cpp 镜像、删模型与工作目录，并做残留检查 |
| `raw/principle-raw.txt` | 两段 Go 程序在 `golang:1.27.1-bookworm` 容器里的真实回显 |
| `raw/prod-llama.txt` | llama-server 启动、timings、前缀缓存、两条失败路径与回滚的真实回显 |
| `raw/teardown.txt` | 退场后的残留检查回显 |

## 怎么跑

实测环境：远程 Ubuntu（Linux 6.8.0-48-generic x86_64），Docker 29.10.2，1 vCPU / 1968 MiB RAM，无 GPU；Go 跑在 `golang:1.27.1-bookworm`（go1.27.1），模型来自 Hugging Face `Qwen/Qwen2.5-0.5B-Instruct-GGUF` 的 `qwen2.5-0.5b-instruct-q4_k_m.gguf`（469 MB）。**不需要显卡**，也不需要宿主机装 Go。

```bash
cd tools/examples/64.7-transformer-inference
# 需要联网下载模型（约 469 MB）；WORK 目录里放模型和编译出的客户端
WORK=/tmp/luban647-work ./run.sh
# 跑完清理：删容器、删 llama.cpp 镜像、删 WORK
WORK=/tmp/luban647-work ./teardown.sh
```

- 如果机器上还没有 llama.cpp 镜像，先执行：
  `docker pull ghcr.io/ggml-org/llama.cpp:server-v1.2.0`
- `run.sh` 只创建 `luban647-*` 容器，只监听 `127.0.0.1:8064`，不会碰机器上的其它容器。
- 跑完服务会自动 `docker rm -f luban647-llama`；镜像和模型留给 `teardown.sh` 清理。

## 实测结果速览（2026-12-18，远程 Ubuntu Docker）

- 原理版：注意力权重 4 行分别是 `1.000`、`0.500/0.500`、`0.333×3`、`0.250×4`；KV Cache 7B 0.50 MiB/token、70B 2.50 MiB/token、70B-GQA 0.31 MiB/token；decode 下界 7B 7.0 ms、70B 70.0 ms（2 TB/s）。
- 生产版镜像：`ghcr.io/ggml-org/llama.cpp:server-v1.2.0`，`version: 1.2.0-dev (build 13368, commit 7b923e60a)`，image id `sha256:e3f7294ef852...`。
- 冷请求（36 prompt tokens → 8 output tokens）：`prompt_per_second=20.885`，`predicted_per_second=7.093`，`cached_tokens=0`。
- 同一 prompt 第二次：`cached_tokens=35`、`cache_n=35`、`prompt_n=1`，墙钟 1.16s（冷请求 2.76s）。
- 失败路径一：2429 tokens 的 prompt 超过 1024 上下文 → HTTP 400 `exceed_context_size_error`。
- 失败路径二：`-m /models/missing.gguf` → `failed to open GGUF file`，退出码 1。
- 回滚：错误配置（`-c 128`，服务端按 256 tokens 报）下 309 tokens 请求 400；改回 `-c 1024` 后同一请求 200，`prompt_n=309`。
- 退场：见 `raw/teardown.txt`。

## 说明与边界

- 远程验证机只有 1 vCPU、无 GPU，数字是 CPU 单线程且机器负载较高时的实测，只用于验证两阶段行为与失败路径，不代表 GPU 吞吐。
- 0.5B 模型只用于把 llama-server 的接口、timings 与上下文限制跑出来，回答质量不具代表性。
- llama-server 默认无 API key 且 CORS 放开（启动日志会警告），示例只绑定 `127.0.0.1`，生产必须放网关后面加鉴权与限流。
- 文章里的 7B/70B 显存数字与 decode 下界来自原理版手算与脚本计算；GPU 上的 vLLM 生产命令在文章里明确标注“本环境无 GPU，未实测”。