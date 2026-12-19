#!/usr/bin/env python3
"""比较两个 rank 的梯度/参数是否同步，或比较两次运行的最终参数。"""
import json
import math
import os
import sys


def load(path):
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def l2(v):
    return math.sqrt(sum(x * x for x in v))


def max_abs_diff(a, b):
    if len(a) != len(b) or not a:
        return float("nan")
    return max(abs(x - y) for x, y in zip(a, b))


def sync(dump_dir):
    r0 = load(os.path.join(dump_dir, "rank0.json"))
    r1 = load(os.path.join(dump_dir, "rank1.json"))
    g0, g1 = r0["step0_grad"], r1["step0_grad"]
    p0, p1 = r0["param_after"], r1["param_after"]
    print(
        f"mode={r0['mode']} world={r0['world']} "
        f"rank0_grad_l2={l2(g0):.6f} rank1_grad_l2={l2(g1):.6f} "
        f"max_abs_grad_diff={max_abs_diff(g0, g1):.8g} "
        f"rank0_param_l2={r0['param_l2_after']:.6f} "
        f"rank1_param_l2={r1['param_l2_after']:.6f} "
        f"max_abs_param_diff={max_abs_diff(p0, p1):.8g}"
    )


def diff(a, b):
    ra, rb = load(a), load(b)
    print(
        f"{os.path.basename(os.path.dirname(a))}/{os.path.basename(a)} vs "
        f"{os.path.basename(os.path.dirname(b))}/{os.path.basename(b)}: "
        f"max_abs_param_diff={max_abs_diff(ra['param_after'], rb['param_after']):.8g} "
        f"param_l2_a={ra['param_l2_after']:.6f} param_l2_b={rb['param_l2_after']:.6f}"
    )


if __name__ == "__main__":
    if sys.argv[1] == "sync":
        sync(sys.argv[2])
    else:
        diff(sys.argv[2], sys.argv[3])