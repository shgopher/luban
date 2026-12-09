#!/usr/bin/env python3
"""生成 34.1 的两张静态图（无第三方依赖，坐标全部由真实数字算出）。

用法：python3 assets/34.1/make-figures.py
输出：assets/34.1/latency-tail.svg、assets/34.1/utilization-knee.svg

数字来源：tools/examples/34.1-metrics（go run . 的真实输出）。
- 97 个 20ms + 3 个 500ms：avg=34.40ms、p50=p95=20ms、p99=500ms；
- 利用率放大：W/Ws = 1/(1-ρ)。
"""
import math
from pathlib import Path

BG = "#fcfbf8"
INK = "#172033"
MUTED = "#667085"
GRID = "#e6e3da"
TEAL = "#0f766e"
WARN = "#b45309"
FONT = "-apple-system, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif"


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="54" font-size="27" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="84" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


def tail_figure():
    w, h = 960, 400
    x0, x1 = 90, 900          # 第 1 个 ~ 第 100 个请求
    y0, y1 = 330, 96          # 0ms ~ 550ms
    ymax = 550.0

    def X(rank):
        return x0 + (rank - 1) / 99 * (x1 - x0)

    def Y(ms):
        return y0 - ms / ymax * (y0 - y1)

    svg = [head(w, h,
                "100 个请求：平均 34.4ms，P99 却是 500ms",
                "把样本按耗时排好序画出来——平均值落在密集区，长尾的 3 个点被摊平了")]

    # 网格与 y 轴刻度
    for ms in (0, 100, 200, 300, 400, 500):
        y = Y(ms)
        svg.append(f'  <line x1="{x0}" y1="{y:.1f}" x2="{x1}" y2="{y:.1f}" stroke="{GRID}" stroke-width="1"/>')
        svg.append(f'  <text x="{x0 - 14}" y="{y + 5:.1f}" font-size="13" fill="{MUTED}" text-anchor="end">{ms}ms</text>')

    # 阶梯：前 97 个 20ms，后 3 个 500ms
    step_y = Y(20)
    svg.append(f'  <path d="M{X(1):.1f} {Y(0):.1f} L{X(1):.1f} {step_y:.1f} L{X(97):.1f} {step_y:.1f} '
               f'L{X(97):.1f} {Y(500):.1f} L{X(100):.1f} {Y(500):.1f}" fill="none" stroke="{TEAL}" stroke-width="3"/>')
    # 密集区填充（看得见「平」）
    svg.append(f'  <rect x="{X(1):.1f}" y="{step_y:.1f}" width="{X(97) - X(1):.1f}" height="{Y(0) - step_y:.1f}" fill="{TEAL}" opacity="0.10"/>')

    # 平均值线
    ym = Y(34.4)
    svg.append(f'  <line x1="{x0}" y1="{ym:.1f}" x2="{x1}" y2="{ym:.1f}" stroke="{WARN}" stroke-width="2" stroke-dasharray="7 5"/>')
    svg.append(f'  <text x="{x0 + 8}" y="{ym - 10:.1f}" font-size="14" font-weight="700" fill="{WARN}">平均 34.4ms（97 个快请求 + 3 个慢请求摊出来的）</text>')

    # P99 标注：第 99 个请求，标签放左上，避免压住曲线
    xp = X(99)
    svg.append(f'  <circle cx="{xp:.1f}" cy="{Y(500):.1f}" r="6" fill="{WARN}"/>')
    svg.append(f'  <line x1="{xp - 18:.1f}" y1="{Y(500):.1f}" x2="{xp - 8:.1f}" y2="{Y(500):.1f}" stroke="{MUTED}" stroke-width="1.2"/>')
    svg.append(f'  <text x="{xp - 26:.1f}" y="{Y(500) + 5:.1f}" font-size="15" font-weight="700" fill="{INK}" text-anchor="end">P99 = 第 99 个 = 500ms</text>')
    svg.append(f'  <text x="{xp - 26:.1f}" y="{Y(500) + 27:.1f}" font-size="13" fill="{MUTED}" text-anchor="end">这 3 个慢请求 = 全部请求的 3%</text>')

    # x 轴
    svg.append(f'  <line x1="{x0}" y1="{y0}" x2="{x1}" y2="{y0}" stroke="{INK}" stroke-width="1.4"/>')
    for rank, label in ((1, "第 1 个"), (50, "第 50 个"), (100, "第 100 个")):
        x = X(rank)
        svg.append(f'  <line x1="{x:.1f}" y1="{y0}" x2="{x:.1f}" y2="{y0 + 6}" stroke="{INK}" stroke-width="1.2"/>')
        svg.append(f'  <text x="{x:.1f}" y="{y0 + 26}" font-size="13" fill="{MUTED}" text-anchor="middle">{label}</text>')
    svg.append(f'  <text x="{(x0 + x1) / 2:.0f}" y="{y0 + 54}" font-size="14" fill="{INK}" text-anchor="middle">请求按耗时排序后的名次（不是时间轴）</text>')
    svg.append(f'  <text x="{X(97) - 6:.1f}" y="{Y(500) - 30:.1f}" font-size="13" fill="{TEAL}" text-anchor="end">第 98 个起：500ms</text>')
    svg.append("</svg>\n")
    return "".join(svg)


def knee_figure():
    w, h = 960, 420
    x0, x1 = 96, 900
    y0, y1 = 340, 100
    ymax = 20.0

    def X(rho):
        return x0 + rho * (x1 - x0)

    def Y(mult):
        return y0 - min(mult, ymax) / ymax * (y0 - y1)

    svg = [head(w, h,
                "利用率 70% 之后：延迟不再线性，而是双曲线",
                "纵轴是响应时间倍数 W/Ws = 1/(1-ρ)：服务时间没变，多出来的全是排队")]

    # 70% 之后的阴影
    svg.append(f'  <rect x="{X(0.7):.1f}" y="{y1}" width="{x1 - X(0.7):.1f}" height="{y0 - y1}" fill="{WARN}" opacity="0.07"/>')
    svg.append(f'  <text x="{X(0.72):.1f}" y="{y0 - 18}" font-size="14" font-weight="700" fill="{WARN}">红线后：流量再涨，延迟按倍数涨</text>')

    for mult in (0, 5, 10, 15, 20):
        y = Y(mult)
        svg.append(f'  <line x1="{x0}" y1="{y:.1f}" x2="{x1}" y2="{y:.1f}" stroke="{GRID}" stroke-width="1"/>')
        svg.append(f'  <text x="{x0 - 14}" y="{y + 5:.1f}" font-size="13" fill="{MUTED}" text-anchor="end">{mult}×</text>')

    # 曲线：ρ 从 0 到 0.95（20× 处正好在顶边）
    pts = []
    rho = 0.0
    while rho <= 0.95001:
        pts.append(f"{X(rho):.1f},{Y(1 / (1 - rho)):.1f}")
        rho += 0.005
    svg.append(f'  <polyline points="{" ".join(pts)}" fill="none" stroke="{TEAL}" stroke-width="3"/>')

    # 关键点
    marks = [(0.5, 2.0, "50% → 2×"), (0.7, 3.3, "70% → 3.3×"), (0.8, 5.0, "80% → 5×"), (0.9, 10.0, "90% → 10×")]
    for rho, mult, label in marks:
        x, y = X(rho), Y(mult)
        svg.append(f'  <circle cx="{x:.1f}" cy="{y:.1f}" r="5" fill="{WARN}"/>')
        dy = -14 if rho != 0.7 else -18
        svg.append(f'  <text x="{x:.1f}" y="{y + dy:.1f}" font-size="13" font-weight="700" fill="{INK}" text-anchor="middle">{label}</text>')

    # 70% 红线
    svg.append(f'  <line x1="{X(0.7):.1f}" y1="{y0}" x2="{X(0.7):.1f}" y2="{y1}" stroke="{WARN}" stroke-width="2" stroke-dasharray="6 5"/>')

    # x 轴
    svg.append(f'  <line x1="{x0}" y1="{y0}" x2="{x1}" y2="{y0}" stroke="{INK}" stroke-width="1.4"/>')
    for rho in (0.0, 0.2, 0.4, 0.6, 0.7, 0.8, 0.9):
        x = X(rho)
        svg.append(f'  <line x1="{x:.1f}" y1="{y0}" x2="{x:.1f}" y2="{y0 + 6}" stroke="{INK}" stroke-width="1.2"/>')
        svg.append(f'  <text x="{x:.1f}" y="{y0 + 26}" font-size="13" fill="{MUTED}" text-anchor="middle">{int(rho * 100)}%</text>')
    svg.append(f'  <text x="{(x0 + x1) / 2:.0f}" y="{y0 + 54}" font-size="14" fill="{INK}" text-anchor="middle">利用率 ρ（有多少时间在忙）</text>')
    svg.append("</svg>\n")
    return "".join(svg)


def main():
    out = Path(__file__).resolve().parent
    (out / "latency-tail.svg").write_text(tail_figure(), encoding="utf-8")
    (out / "utilization-knee.svg").write_text(knee_figure(), encoding="utf-8")
    print("wrote", out / "latency-tail.svg")
    print("wrote", out / "utilization-knee.svg")


if __name__ == "__main__":
    main()
