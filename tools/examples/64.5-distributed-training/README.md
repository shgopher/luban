# 64.5 分布式训练示例

对应章节：[64.5 分布式训练](../../../v2/L4-组件与技术/64-机器学习系统/64.5-分布式训练.md)。

所有数字来自真实运行，原始回显在 `principle/raw.txt` 与 `production/raw/`。

## 目录

| 路径 | 内容 |
|---|---|
| `principle/main.go` | 原理版：只依赖 Go 标准库。模拟 4 rank ring all-reduce 的逐步搬运；计算 1GB 梯度在 10GB/s、2GB/s 下的扩展效率；计算 7B 模型 8 卡的 ZeRO-1/2/3 显存；模拟 4 stage × 4 micro-batch 的 GPipe 调度并算气泡 |
| `principle/raw.txt` | 原理版真实输出（远程 Ubuntu Docker，`golang:1.27.1-bookworm`） |
| `production/Dockerfile` | `python:3.11-slim` + `torch==2.15.0+cpu`（CPU 版 PyTorch，gloo 后端） |
| `production/train.py` | 生产版：PyTorch DDP 两进程训练，支持 `ddp` / `noddp` / `device-ids` / `no-sampler` / `stall` 模式与 checkpoint 保存/恢复 |
| `production/compare.py` | 比较两个 rank 的梯度/参数是否同步，或比较两次运行的最终参数 |
| `production/raw/*.log` | 生产版各场景真实回显：`env`、`ddp`、`noddp`、`compare-ddp`、`compare-noddp`、`fail-device-ids`、`fail-stall`、`fail-no-sampler`、`single`、`ckpt-save`、`ckpt-resume`、`compare-resume` |

## 真实环境

- 原理版：远程 Ubuntu 24.04.1 LTS 服务器，Docker 29.10.2，1 vCPU / 1.9 GiB 内存，镜像 `golang:1.27.1-bookworm`，`GO111MODULE=off go run main.go`
- 生产版：本地 macOS arm64（Docker Desktop 29.9.2）的 Docker，镜像 `python:3.11-slim`（容器内 Python 3.11.18），`torch==2.15.0+cpu`，`gloo` 后端；远程服务器内存不足以同时跑两个 PyTorch 进程，故生产版回退到本地 Docker，验证后已删除容器、镜像和临时目录
- 生产版无 GPU，`cuda_available=False`、`nccl=False`：只验证 DDP 的同步语义和失败路径，不能代表 GPU/NCCL 性能

## 跑法

### 原理版

```bash
cd principle
docker run --rm -v "$PWD:/app" -w /app golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'
```

### 生产版

```bash
cd production
docker build -t luban-64.5-torch .

# 1) DDP 两进程梯度同步（正常路径）
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  torchrun --nproc_per_node=2 --master_port=29645 train.py --mode ddp --dump out/ddp
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  python compare.py sync out/ddp

# 2) 对照：去掉 DDP，各 rank 独立训练（参数会分叉）
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  torchrun --nproc_per_node=2 --master_port=29645 train.py --mode noddp --dump out/noddp
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  python compare.py sync out/noddp

# 3) 失败路径 1：CPU 上传 device_ids=[local_rank] → ValueError
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  torchrun --nproc_per_node=2 --master_port=29646 train.py --mode device-ids

# 4) 失败路径 2：一张 rank 卡 30 秒 → 另一 rank 5 秒超时
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  torchrun --nproc_per_node=2 --master_port=29648 train.py --mode stall

# 5) 失败路径 3：不用 DistributedSampler → 两个 rank 吃同一批样本
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  torchrun --nproc_per_node=2 --master_port=29647 train.py --mode no-sampler --steps 2

# 6) 可退：单进程回退
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  torchrun --nproc_per_node=1 --master_port=29649 train.py --mode ddp --dump out/single

# 7) 可退：checkpoint 保存 4 步后恢复跑完 8 步，与不中断 8 步对比
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  torchrun --nproc_per_node=2 --master_port=29650 train.py --mode ddp --steps 8 \
  --stop-after 4 --save-ckpt out/ckpt
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  torchrun --nproc_per_node=2 --master_port=29651 train.py --mode ddp --steps 8 \
  --resume out/ckpt --dump out/resumed
docker run --rm -v "$PWD:/work" -w /work luban-64.5-torch \
  python compare.py diff out/ddp/rank0.json out/resumed/rank0.json
```