#!/usr/bin/env python3
"""64.5 生产版：CPU + gloo 两进程 PyTorch DDP 最小验证。

运行（容器内）：
  torchrun --nproc_per_node=2 train.py --mode ddp --dump out/ddp
  torchrun --nproc_per_node=2 train.py --mode noddp --dump out/noddp
  torchrun --nproc_per_node=2 train.py --mode device-ids
  torchrun --nproc_per_node=2 train.py --mode no-sampler --steps 2
  torchrun --nproc_per_node=2 train.py --mode stall
  torchrun --nproc_per_node=2 train.py --mode ddp --steps 8 --dump out/full
  torchrun --nproc_per_node=2 train.py --mode ddp --steps 8 --stop-after 4 --save-ckpt out/ckpt
  torchrun --nproc_per_node=2 train.py --mode ddp --steps 8 --resume out/ckpt --dump out/resumed
  torchrun --nproc_per_node=1 train.py --mode ddp --steps 8 --dump out/single
"""

import argparse
import json
import os
import time
from datetime import timedelta

import torch
import torch.distributed as dist
from torch.nn.parallel import DistributedDataParallel as DDP
from torch.utils.data import DataLoader, Dataset, DistributedSampler

torch.set_num_threads(1)


class ToyDataset(Dataset):
    """固定种子的 64 条样本：8 维特征，1 维回归目标。"""

    def __init__(self, n=64, d=8):
        g = torch.Generator().manual_seed(20261218)
        self.x = torch.randn(n, d, generator=g)
        self.y = torch.randn(n, 1, generator=g)

    def __len__(self):
        return len(self.x)

    def __getitem__(self, i):
        return self.x[i], self.y[i], i


def build_model():
    # 每个 rank 用同一个种子建模型，保证初始参数完全相同
    torch.manual_seed(20261218)
    return torch.nn.Sequential(
        torch.nn.Linear(8, 4),
        torch.nn.ReLU(),
        torch.nn.Linear(4, 1),
    )


def l2(vals):
    return sum(v * v for v in vals) ** 0.5


def grad_flat(model):
    out = []
    for p in model.parameters():
        if p.grad is not None:
            out.extend(p.grad.detach().float().flatten().tolist())
    return out


def param_flat(model):
    out = []
    for p in model.parameters():
        out.extend(p.detach().float().flatten().tolist())
    return out


def param_l2(model):
    return sum(p.detach().pow(2).sum().item() for p in model.parameters()) ** 0.5


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--mode",
        choices=["ddp", "noddp", "device-ids", "no-sampler", "stall"],
        default="ddp",
    )
    ap.add_argument("--steps", type=int, default=8)
    ap.add_argument("--batch-size", type=int, default=4)
    ap.add_argument("--lr", type=float, default=1e-3)
    ap.add_argument("--dump", default="")
    ap.add_argument("--save-ckpt", default="")
    ap.add_argument("--resume", default="")
    ap.add_argument("--stop-after", type=int, default=0)
    args = ap.parse_args()

    rank = int(os.environ.get("RANK", "0"))
    world = int(os.environ.get("WORLD_SIZE", "1"))
    local_rank = int(os.environ.get("LOCAL_RANK", "0"))
    use_dist = args.mode in ("ddp", "device-ids", "no-sampler", "stall")
    backend = "gloo" if use_dist else "none"
    if use_dist:
        timeout = timedelta(seconds=5) if args.mode == "stall" else timedelta(seconds=60)
        dist.init_process_group(backend="gloo", timeout=timeout)
    print(
        f"[rank{rank}] pid={os.getpid()} mode={args.mode} backend={backend} "
        f"WORLD_SIZE={world} RANK={rank} LOCAL_RANK={local_rank} "
        f"torch={torch.__version__} cuda_available={torch.cuda.is_available()} "
        f"threads={torch.get_num_threads()}",
        flush=True,
    )

    ds = ToyDataset()
    if args.mode == "no-sampler":
        sampler = None
        loader = DataLoader(ds, batch_size=args.batch_size, shuffle=False)
        samples_on_rank = len(ds)
    else:
        sampler = DistributedSampler(
            ds, num_replicas=world, rank=rank, shuffle=True, seed=20261218
        )
        sampler.set_epoch(0)
        loader = DataLoader(ds, batch_size=args.batch_size, sampler=sampler)
        samples_on_rank = len(sampler)
    print(
        f"[rank{rank}] dataset_total={len(ds)} samples_on_this_rank={samples_on_rank} "
        f"steps={args.steps} batch_size={args.batch_size}",
        flush=True,
    )

    model = build_model()
    optimizer = torch.optim.Adam(model.parameters(), lr=args.lr)
    start_step = 0
    if args.resume:
        path = os.path.join(args.resume, f"ckpt-rank{rank}.pt")
        ckpt = torch.load(path, map_location="cpu", weights_only=False)
        model.load_state_dict(ckpt["model"])
        optimizer.load_state_dict(ckpt["optimizer"])
        torch.set_rng_state(ckpt["rng"])
        start_step = ckpt["step"]
        print(f"[rank{rank}] resumed from {path} step={start_step}", flush=True)

    train_model = model
    if args.mode == "device-ids":
        try:
            DDP(model, device_ids=[local_rank])
        except Exception as e:  # CPU 上照抄 GPU 写法会在这里失败
            print(f"[rank{rank}] FAILED: {type(e).__name__}: {e}", flush=True)
            dist.destroy_process_group()
            raise SystemExit(1)
    elif args.mode in ("ddp", "no-sampler", "stall"):
        train_model = DDP(model)

    step0_grad = None
    last_grads = []
    step_times = []
    steps_done = 0
    t0 = time.perf_counter()
    for idx, (x, y, sample_ids) in enumerate(loader):
        step = idx
        if step < start_step:
            continue
        if step >= args.steps:
            break
        if args.mode == "stall" and rank == 1 and step == 1:
            print(
                f"[rank{rank}] simulating stalled rank: sleep 30s before step {step}",
                flush=True,
            )
            time.sleep(30)
        t_step = time.perf_counter()
        pred = train_model(x)
        loss = ((pred - y) ** 2).mean()
        loss.backward()
        grads = grad_flat(model)
        last_grads = grads
        if step == 0:
            step0_grad = grads
        loss_mean = loss.detach().clone()
        if use_dist:
            dist.all_reduce(loss_mean, op=dist.ReduceOp.AVG)
        if step == 0:
            head = ", ".join(f"{v:.6f}" for v in grads[:3])
            print(
                f"[rank{rank}] step=0 samples={sample_ids.tolist()} "
                f"loss={loss.item():.6f} loss_allreduce_mean={loss_mean.item():.6f} "
                f"grad_l2={l2(grads):.6f} grad_head=[{head}] "
                f"step_time_ms={(time.perf_counter()-t_step)*1000:.1f}",
                flush=True,
            )
        optimizer.step()
        optimizer.zero_grad(set_to_none=True)
        step_times.append((time.perf_counter() - t_step) * 1000)
        steps_done += 1
        if args.stop_after and steps_done >= args.stop_after:
            break

    elapsed = time.perf_counter() - t0
    mean_ms = sum(step_times) / len(step_times) if step_times else 0.0
    print(
        f"[rank{rank}] SUMMARY mode={args.mode} rank={rank} world={world} "
        f"samples_seen={steps_done * args.batch_size} steps={steps_done + start_step} "
        f"grad_l2_last={l2(last_grads):.6f} param_l2_after={param_l2(model):.6f} "
        f"train_seconds={elapsed:.3f} mean_step_ms={mean_ms:.1f}",
        flush=True,
    )

    if args.save_ckpt:
        os.makedirs(args.save_ckpt, exist_ok=True)
        path = os.path.join(args.save_ckpt, f"ckpt-rank{rank}.pt")
        torch.save(
            {
                "step": steps_done + start_step,
                "model": model.state_dict(),
                "optimizer": optimizer.state_dict(),
                "rng": torch.get_rng_state(),
            },
            path,
        )
        print(
            f"[rank{rank}] saved checkpoint {path} step={steps_done + start_step} "
            f"bytes={os.path.getsize(path)}",
            flush=True,
        )

    if args.dump:
        os.makedirs(args.dump, exist_ok=True)
        path = os.path.join(args.dump, f"rank{rank}.json")
        with open(path, "w", encoding="utf-8") as f:
            json.dump(
                {
                    "mode": args.mode,
                    "rank": rank,
                    "world": world,
                    "steps": steps_done + start_step,
                    "step0_grad": step0_grad or [],
                    "param_after": param_flat(model),
                    "param_l2_after": param_l2(model),
                },
                f,
            )

    if use_dist:
        dist.destroy_process_group()


if __name__ == "__main__":
    main()