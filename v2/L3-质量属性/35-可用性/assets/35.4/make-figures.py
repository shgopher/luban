#!/usr/bin/env python3
"""生成 35.4 的两张静态图（无第三方依赖，坐标全部由真实数字算出）。

用法：python3 v2/L3-质量属性/35-可用性/assets/35.4/make-figures.py
输出：assets/35.4/slow-vs-dead.svg、assets/35.4/phi-tiers.svg

数字来源：tools/examples/35.4-detector 的真实输出（go run .）。
- 两条链路心跳均值都是 1.000s，样本标准差 0.137s / 0.524s（n=10）；
- φ=3 的检出时刻：1.42s / 2.62s；φ=1: 1.18s / 1.67s；φ=8: 1.77s / 3.94s；
- 固定 3s 超时在抖动大链路上的误判率 6.84e-05（每小时 0.25 次）；
- φ(t) 曲线由 φ(t) = -log10(Q((t-μ)/σ)) 直接算出，与 Go 程序同一公式。
"""
import math
from pathlib import Path

BG = "#fcfbf8"
INK = "#172033"
MUTED = "#667085"
GRID = "#e6e3da"
TEAL = "#0f766e"
WARN = "#b45309"
DANGER = "#b91c1c"
FONT = "-apple-system, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif"

OUT = Path(__file__).resolve().parent
MU, SIG_CALM, SIG_NOISY = 1.0, 0.13744, 0.52390


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


def tail(z):
    return 0.5 * math.erfc(z / math.sqrt(2))


def phi(t, sigma):
    p = tail((t - MU) / sigma)
    if p <= 1e-16:
        return 16.0
    return -math.log10(p)


def time_at(target, sigma):
    lo, hi = 0.0, 1e4
    for _ in range(200):
        mid = (lo + hi) / 2
        if phi(mid, sigma) < target:
            lo = mid
        else:
            hi = mid
    return hi


# ---------------- 图一：同一秒的“判死”，在两条时间线上一个对一个错 ----------------

def slow_vs_dead():
    w, h = 1000, 620
    x0, x1 = 90, 940           # 时间轴 0 → 4.2s
    scale = (x1 - x0) / 4.2

    def X(t):
        return x0 + t * scale

    s = [head(w, h,
              "同一秒的判死：A 是虚惊，B 是真的死了",
              "第 1.0 秒时两条时间线掌握的证据完全一样；固定超时只能在这里猜，φ 把动作推到 1.42s")]

    rows = [
        ("A 只是慢：GC / STW 卡了 1.20s，心跳随后到达", 230, TEAL, True,
         "1.20s 心跳到达 → 摘掉的是活节点，流量白白转移"),
        ("B 真死了：0s 那次心跳是最后一次", 470, DANGER, False,
         "1.42s 才到阈值 → 进入观察 / 切换流程（还差租约与 fencing）"),
    ]
    for title, y, color, survives, outcome in rows:
        s.append(f'  <text x="{x0}" y="{y - 118}" font-size="17" font-weight="600" fill="{INK}">{title}</text>')
        s.append(f'  <line x1="{x0}" y1="{y}" x2="{x1}" y2="{y}" stroke="{GRID}" stroke-width="2"/>')
        for k in range(0, 5):
            t = k * 1.0
            s.append(f'  <line x1="{X(t)}" y1="{y}" x2="{X(t)}" y2="{y + 7}" stroke="{GRID}" stroke-width="2"/>')
            s.append(f'  <text x="{X(t) - 10}" y="{y + 26}" font-size="12" fill="{MUTED}">{t:.0f}s</text>')
        # 最后一次心跳
        s.append(f'  <line x1="{X(0)}" y1="{y - 42}" x2="{X(0)}" y2="{y + 8}" stroke="{MUTED}" stroke-width="1.5" stroke-dasharray="4 4"/>')
        s.append(f'  <circle cx="{X(0)}" cy="{y}" r="6.5" fill="{color}"/>')
        s.append(f'  <text x="{X(0) + 12}" y="{y - 16}" font-size="12" fill="{MUTED}">最后一次心跳 t=0</text>')

        # 固定超时 1.0s 判死（标签放线左侧，避开 φ 的线）
        s.append(f'  <line x1="{X(1.0)}" y1="{y - 36}" x2="{X(1.0)}" y2="{y}" stroke="{DANGER}" stroke-width="2.5"/>')
        s.append(f'  <text x="{X(1.0) - 8}" y="{y - 44}" font-size="13" font-weight="600" fill="{DANGER}" text-anchor="end">固定 T=1s,k=1,n=1：1.0s 判死</text>')

        # φ=3 的阈值时刻（标签放线右侧）
        s.append(f'  <line x1="{X(1.425)}" y1="{y - 76}" x2="{X(1.425)}" y2="{y}" stroke="{TEAL}" stroke-width="2.5" stroke-dasharray="6 4"/>')
        s.append(f'  <text x="{X(1.425) + 8}" y="{y - 84}" font-size="13" font-weight="600" fill="{TEAL}">φ=3：1.42s 才到阈值</text>')

        if survives:
            s.append(f'  <circle cx="{X(1.20)}" cy="{y}" r="6.5" fill="{TEAL}"/>')
            s.append(f'  <text x="{X(1.20) - 18}" y="{y + 62}" font-size="12" fill="{TEAL}">1.20s 心跳到达</text>')
        else:
            s.append(f'  <line x1="{X(0.05)}" y1="{y}" x2="{x1}" y2="{y}" stroke="{DANGER}" stroke-width="1.5" stroke-dasharray="3 7" opacity="0.5"/>')
            s.append(f'  <text x="{x1 - 8}" y="{y - 14}" font-size="12" fill="{DANGER}" text-anchor="end">此后没有任何心跳</text>')

        s.append(f'  <text x="{x0}" y="{y + 88}" font-size="13.5" fill="{INK}">→ {outcome}</text>')

    s.append(f'  <text x="{x0}" y="576" font-size="14" fill="{INK}">到第 1.0 秒，A 和 B 能观测到的事实一模一样：距上次心跳 1.0s，之后什么都没有。</text>')
    s.append(f'  <text x="{x0}" y="602" font-size="14" fill="{MUTED}">“它死了”是推断，不是观测；固定超时把推断当结论，φ 只是把推断的把握程度量化。</text>')
    s.append('</svg>\n')
    (OUT / "slow-vs-dead.svg").write_text("\n".join(s), encoding="utf-8")


# ---------------- 图二：同一个 φ，两条链路等的时间不同 ----------------

def phi_tiers():
    w, h = 1000, 680
    x0, y0 = 100, 470          # 原点
    x1, y1 = 900, 150
    t_max = 4.2
    sx, sy = (x1 - x0) / t_max, (y0 - y1) / 9.0

    def PX(t):
        return x0 + t * sx

    def PY(p):
        return y0 - p * sy

    s = [head(w, h,
              "同一个 φ，两条链路等到的时间不一样",
              "纵轴是怀疑度 φ，横轴是距上次心跳的时间；阈值不变，穿过它的时刻随网络抖动伸缩")]

    for t in range(0, 5):
        s.append(f'  <line x1="{PX(t)}" y1="{y0}" x2="{PX(t)}" y2="{y0 + 6}" stroke="{INK}" stroke-width="1"/>')
        s.append(f'  <text x="{PX(t) - 12}" y="{y0 + 26}" font-size="12" fill="{MUTED}">{t}s</text>')
    s.append(f'  <text x="{x1 - 96}" y="{y0 + 46}" font-size="12" fill="{MUTED}">距上次心跳的时间</text>')
    s.append(f'  <line x1="{x0}" y1="{y0}" x2="{x1}" y2="{y0}" stroke="{INK}" stroke-width="1.5"/>')
    s.append(f'  <line x1="{x0}" y1="{y0}" x2="{x0}" y2="{y1 - 30}" stroke="{INK}" stroke-width="1.5"/>')
    s.append(f'  <text x="{x0 - 6}" y="{y1 - 44}" font-size="13" fill="{MUTED}" text-anchor="start">φ</text>')

    for p in range(1, 10):
        s.append(f'  <line x1="{x0}" y1="{PY(p)}" x2="{x1}" y2="{PY(p)}" stroke="{GRID}" stroke-width="1"/>')
        s.append(f'  <text x="{x0 - 24}" y="{PY(p) + 4}" font-size="12" fill="{MUTED}">{p}</text>')

    tiers = [(1, "φ=1 只够记录", 1.18, 1.67), (3, "φ=3 告警", 1.42, 2.62), (8, "φ=8 摘流量", 1.77, 3.94)]
    for p, label, tc, tn in tiers:
        s.append(f'  <line x1="{x0}" y1="{PY(p)}" x2="{x1}" y2="{PY(p)}" stroke="{WARN}" stroke-width="1.2" stroke-dasharray="5 5" opacity="0.65"/>')
        s.append(f'  <text x="{x0 + 14}" y="{PY(p) - 7}" font-size="12" fill="{WARN}">{label}</text>')

    def curve(sigma, color, dash, width):
        segs, cur = [], []
        t = 0.0
        while t <= t_max + 0.001:
            v = phi(t, sigma)
            if v <= 9.2:
                cur.append(f"{PX(t):.1f},{PY(v):.1f}")
            elif cur:
                segs.append(cur)
                cur = []
            t += 0.02
        if cur:
            segs.append(cur)
        style = f' stroke-dasharray="{dash}"' if dash else ""
        return "".join(
            f'  <polyline points="{" ".join(seg)}" fill="none" stroke="{color}" stroke-width="{width}"{style}/>\n'
            for seg in segs
        )

    s.append(curve(SIG_NOISY, WARN, "8 5", 2.2))
    s.append(curve(SIG_CALM, TEAL, "", 2.8))

    marks = [(1, 1.18, TEAL, -46, -10), (3, 1.42, TEAL, 12, -10), (8, 1.77, TEAL, 12, -10),
             (1, 1.67, WARN, -10, -12), (3, 2.62, WARN, -14, -12), (8, 3.94, WARN, 10, 22)]
    for p, t, color, dx, dy in marks:
        s.append(f'  <circle cx="{PX(t)}" cy="{PY(p)}" r="5" fill="{color}"/>')
        s.append(f'  <text x="{PX(t) + dx}" y="{PY(p) + dy}" font-size="12" fill="{color}">{t:.2f}s</text>')

    # 图例放轴下方
    ly = y0 + 84
    s.append(f'  <line x1="{x0 + 10}" y1="{ly}" x2="{x0 + 54}" y2="{ly}" stroke="{TEAL}" stroke-width="2.8"/>')
    s.append(f'  <text x="{x0 + 64}" y="{ly + 5}" font-size="13" fill="{INK}">抖动小（σ=0.137s）：φ=3 在 1.42s 到</text>')
    s.append(f'  <line x1="{x0 + 340}" y1="{ly}" x2="{x0 + 384}" y2="{ly}" stroke="{WARN}" stroke-width="2.2" stroke-dasharray="8 5"/>')
    s.append(f'  <text x="{x0 + 394}" y="{ly + 5}" font-size="13" fill="{INK}">抖动大（σ=0.524s）：同一个 φ=3 要等到 2.62s</text>')
    s.append(f'  <text x="40" y="{ly + 52}" font-size="14" fill="{INK}">两条曲线斜率不同，但穿过同一层阈值的高度相同：误判率被钉住，只有等待时间在动。</text>')
    s.append(f'  <text x="40" y="{ly + 80}" font-size="13" fill="{MUTED}">抖动小的曲线超过 φ=9 后画出了图外——那里已经没有“活着的可能”可讨论，只剩流程问题。</text>')
    s.append('</svg>\n')
    (OUT / "phi-tiers.svg").write_text("\n".join(s), encoding="utf-8")


if __name__ == "__main__":
    slow_vs_dead()
    phi_tiers()
    print("wrote", OUT / "slow-vs-dead.svg")
    print("wrote", OUT / "phi-tiers.svg")
    print("cross:", {t: round(time_at(t, SIG_CALM), 3) for t in (1, 3, 8)},
          {t: round(time_at(t, SIG_NOISY), 3) for t in (1, 3, 8)})
