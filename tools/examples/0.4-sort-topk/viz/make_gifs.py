#!/usr/bin/env python3
"""把 capture.js 导出的 PNG 帧合成 GIF。

用法：
  node capture.js /tmp/0.4frames
  python3 make_gifs.py /tmp/0.4frames ../../../v2/内功/0-内功/assets/0.4/gif

输出五段动画：insertion / merge / quick / heap / topk。
每帧先缩到 1000 宽（画布是 2 倍图，缩回来文字仍然清晰），再量化成 128 色调色板。
"""
import sys
from pathlib import Path
from PIL import Image

# 每段的帧间隔（毫秒）：快的算法步数多，间隔短一点；结论帧停久一点
DURATIONS = {
    "insertion": 450,
    "merge": 850,
    "quick": 900,
    "heap": 650,
    "topk": 1200,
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
    frames = [f.quantize(colors=COLORS, method=Image.MEDIANCUT) for f in frames]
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
    src_root = Path(sys.argv[1] if len(sys.argv) > 1 else "/tmp/0.4frames")
    out_dir = Path(sys.argv[2] if len(sys.argv) > 2 else "gif")
    total = 0
    for name, step_ms in DURATIONS.items():
        kb = build(src_root / name, out_dir / f"{name}.gif", step_ms)
        total += kb or 0
    print(f"合计 {total:.0f} KB")


if __name__ == "__main__":
    main()
