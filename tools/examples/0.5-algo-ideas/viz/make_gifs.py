#!/usr/bin/env python3
"""把 capture.js 导出的 PNG 帧合成 GIF。

用法：
  node capture.js /tmp/0.5frames /tmp/0.5keyframes
  python3 make_gifs.py /tmp/0.5frames ../../../v2/内功/0-内功/assets/0.5/gif

输出三段动画：divide-sum / interval-greedy / nqueens。
每帧先缩到 1000 宽（画布是 2 倍图，缩回来文字仍然清晰），再量化成 128 色调色板。
"""
import sys
from pathlib import Path
from PIL import Image

# 每段的帧间隔（毫秒）：区间调度要看清 last 的变化，放慢一点
DURATIONS = {
    "divide-sum": 900,
    "interval-greedy": 1100,
    "nqueens": 800,
}
WIDTH = 1000
COLORS = 128


def build(src: Path, dst: Path, step_ms: int):
    files = sorted(src.glob("*.png"))
    if not files:
        print(f"跳过 {src.name}：没有帧")
        return None
    frames = []
    for f in files:
        im = Image.open(f).convert("RGB")
        h = round(im.height * WIDTH / im.width)
        frames.append(im.resize((WIDTH, h), Image.LANCZOS))
    # 128 色不变，但用八叉树调色板：大面积留白 + 细文字的页面，八叉树比中位切分
    # 少很多噪点，同样的 128 色能把 nqueens 从 741 KB 降到 430 KB 左右（不缩宽度、不删帧）。
    frames = [f.quantize(colors=COLORS, method=Image.Quantize.FASTOCTREE) for f in frames]
    durations = [step_ms] * len(frames)
    durations[0] = max(durations[0], 900)   # 第一帧停一下，让读者看清起点
    durations[-1] = step_ms * 2              # 最后一帧停久一点
    dst.parent.mkdir(parents=True, exist_ok=True)
    frames[0].save(
        dst,
        save_all=True,
        append_images=frames[1:],
        duration=durations,
        loop=0,
        optimize=True,
        disposal=2,
    )
    kb = dst.stat().st_size / 1024
    print(f"{dst.name}: {len(frames)} 帧, {kb:.0f} KB")
    return kb


def main():
    src_root = Path(sys.argv[1] if len(sys.argv) > 1 else "/tmp/0.5frames")
    out_dir = Path(sys.argv[2] if len(sys.argv) > 2 else "gif")
    total = 0
    for name, step_ms in DURATIONS.items():
        kb = build(src_root / name, out_dir / f"{name}.gif", step_ms)
        total += kb or 0
    print(f"合计 {total:.0f} KB")


if __name__ == "__main__":
    main()
