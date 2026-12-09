#!/usr/bin/env python3
"""生成 35.2 的两张静态图（无第三方依赖，坐标全部由真实数字算出）。

用法：python3 v2/L3-质量属性/35-可用性/assets/35.2/make-figures.py
输出：assets/35.2/sli-two-lenses.svg、assets/35.2/budget-timeline.svg

数字来源：tools/examples/35.2-slo-budget 的真实输出（go run .）。
- 一个月 43200 分钟、每分钟 600 个用户请求、SLO 99.95% → 月预算 21.6 分钟；
- 四起故障：12 + 4 + 2 + 6 = 24 分钟，SLI 99.9444%，预算用掉 111.1%；
- 故障期间请求去向：5% 缓存命中、40% 500、55% 客户端超时；
- 两种口径：只数 5xx → 44.4% 预算；算上超时 → 105.6% 预算。
"""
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


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


def sli_two_lenses():
    w, h = 980, 590
    svg = [head(w, h,
                "同一个 24 分钟故障，三种算法算出三个数",
                "前两行分母都是 25920000 个请求，差别全在分子；第三行连记账单位都换成了分钟")]

    # ---- 上：故障期间每分钟 600 个请求的去向
    bx0, bx1 = 150, 870
    bw = bx1 - bx0
    by = 150
    bh = 46
    svg.append(f'  <text x="40" y="128" font-size="15" font-weight="700" fill="{INK}">'
               f'故障期间，每分钟 600 个请求去了哪</text>')
    segs = [(0.05, "5% 命中本地缓存（算成功）", TEAL), (0.40, "40% 拿到 500", WARN),
            (0.55, "55% 客户端超时（没有响应码）", DANGER)]
    x = bx0
    for frac, label, color in segs:
        segw = bw * frac
        svg.append(f'  <rect x="{x:.1f}" y="{by}" width="{segw:.1f}" height="{bh}" fill="{color}" opacity="0.85"/>')
        # 比例标签放条内，说明放条下，避免短条放不下
        if segw > 60:
            svg.append(f'  <text x="{x + segw / 2:.1f}" y="{by + 29}" font-size="14" font-weight="700" '
                       f'fill="#ffffff" text-anchor="middle">{label.split("（")[0] if "（" in label else label.split(" ")[0]}</text>')
        x += segw
    svg.append(f'  <text x="{bx0}" y="{by + bh + 22}" font-size="13" fill="{TEAL}">■ 5% 缓存命中</text>')
    svg.append(f'  <text x="{bx0 + 120}" y="{by + bh + 22}" font-size="13" fill="{WARN}">■ 40% 返回 500</text>')
    svg.append(f'  <text x="{bx0 + 250}" y="{by + bh + 22}" font-size="13" fill="{DANGER}">■ 55% 客户端超时</text>')
    svg.append(f'  <text x="{bx1}" y="{by + bh + 22}" font-size="13" fill="{MUTED}" text-anchor="end">'
               f'（共 24 分钟，每分钟 600 个请求）</text>')

    # ---- 下：三条记账线，条长 = 预算用掉的比例
    svg.append(f'  <text x="40" y="292" font-size="15" font-weight="700" fill="{INK}">'
               f'同一批故障，账本上烧掉多少月预算（21.6 分钟 = 100%）</text>')
    y0, row_h, bar_h = 330, 70, 30
    px0, full = 300, 520  # full：100% 预算的像素长度，比例 1% = 5.2px
    scale = full / 100.0
    rows = [
        ("只数 5xx", 44.4, "SLI 99.9778% → 达标，只花掉 9.6 分钟，还剩 12 分钟", TEAL, False),
        ("按请求（含超时）", 105.6, "SLI 99.9472% → 超预算：用掉 22.8 分钟，透支 1.2 分钟", DANGER, True),
        ("按分钟", 111.1, "SLI 99.9444% → 超预算，透支 2.4 分钟", DANGER, True),
    ]
    for i, (name, used, note, color, over) in enumerate(rows):
        y = y0 + i * row_h
        svg.append(f'  <text x="{px0 - 16}" y="{y + bar_h / 2 + 5}" font-size="14" fill="{INK}" '
                   f'text-anchor="end">{name}</text>')
        svg.append(f'  <rect x="{px0}" y="{y}" width="{full}" height="{bar_h}" fill="{GRID}" opacity="0.55"/>')
        barlen = min(used, 125) * scale
        svg.append(f'  <rect x="{px0}" y="{y}" width="{barlen:.1f}" height="{bar_h}" fill="{color}" '
                   f'opacity="{0.9 if over else 0.75}"/>')
        svg.append(f'  <text x="{px0 + barlen + 10:.1f}" y="{y + bar_h / 2 + 5}" font-size="14" '
                   f'font-weight="700" fill="{color}">{used:.1f}%</text>')
        svg.append(f'  <text x="{px0}" y="{y + bar_h + 18}" font-size="12" '
                   f'fill="{MUTED}">{note}</text>')

    # 预算用尽竖线
    xe = px0 + full
    svg.append(f'  <line x1="{xe}" y1="{y0 - 18}" x2="{xe}" y2="{y0 + 3 * row_h - 24}" '
               f'stroke="{INK}" stroke-width="1.6" stroke-dasharray="6 4"/>')
    svg.append(f'  <text x="{xe + 8}" y="{y0 - 24}" font-size="13" font-weight="700" fill="{INK}">预算用尽</text>')

    svg.append(f'  <text x="40" y="{h - 26}" font-size="13" fill="{MUTED}">'
               f'读法：前两行分母一样，差别只在「坏请求」怎么定义；第三行按分钟记账，口径一变，达标变超预算。</text>')
    svg.append("</svg>\n")
    return "".join(svg)


def budget_timeline():
    w, h = 980, 470
    svg = [head(w, h,
                "一个月 21.6 分钟预算，四起故障就透支了",
                "SLO 99.95%、月窗口 30 天；横轴是日期，纵轴是还剩多少分钟可故障")]

    x0, x1 = 210, 900
    yz, scale = 330.0, 8.6  # 0 分钟处 y=330，每 1 分钟 8.6px

    def X(day):
        return x0 + day / 30 * (x1 - x0)

    def Y(m):
        return yz - m * scale

    # 参考线
    for m, label, color, dash in ((21.6, "21.6 分（满额）", MUTED, "4 4"),
                                  (10.8, "10.8 分（50%，收紧）", WARN, "6 4"),
                                  (4.32, "4.3 分（20%，冻结）", DANGER, "6 4")):
        y = Y(m)
        svg.append(f'  <line x1="{x0}" y1="{y:.1f}" x2="{x1}" y2="{y:.1f}" stroke="{color}" '
                   f'stroke-width="1.2" stroke-dasharray="{dash}" opacity="0.8"/>')
        svg.append(f'  <text x="{x0 - 12}" y="{y + 4:.1f}" font-size="12" fill="{color}" '
                   f'text-anchor="end">{label}</text>')

    # 0 线加粗：预算用尽
    svg.append(f'  <line x1="{x0}" y1="{Y(0):.1f}" x2="{x1}" y2="{Y(0):.1f}" stroke="{INK}" stroke-width="1.8"/>')
    svg.append(f'  <text x="{x0 - 12}" y="{Y(0) + 4:.1f}" font-size="12" font-weight="700" fill="{INK}" '
               f'text-anchor="end">0（用尽）</text>')

    # 阶梯
    steps = [(0, 21.6), (3, 21.6), (3, 9.6), (11, 9.6), (11, 5.6), (18, 5.6),
             (18, 3.6), (24, 3.6), (24, -2.4), (30, -2.4)]
    d = f"M{X(steps[0][0]):.1f} {Y(steps[0][1]):.1f}"
    for day, m in steps[1:]:
        d += f" L{X(day):.1f} {Y(m):.1f}"
    svg.append(f'  <path d="{d}" fill="none" stroke="{TEAL}" stroke-width="3.2"/>')

    # 透支区填充
    svg.append(f'  <rect x="{X(24):.1f}" y="{Y(0):.1f}" width="{X(30) - X(24):.1f}" '
               f'height="{Y(-2.4) - Y(0):.1f}" fill="{DANGER}" opacity="0.12"/>')

    # 事件标注：每个点单独指定偏移，避免压住阶梯和参考线
    events = [(3, 21.6, "12 分钟 主库切换", 0, -16, "middle"),
              (11, 9.6, "4 分钟 发布回滚", 0, -16, "middle"),
              (18, 5.6, "2 分钟 网络抖动", 0, 24, "middle"),
              (24, 3.6, "6 分钟 缓存雪崩", -12, -18, "end")]
    for day, base, label, dx, dy, anchor in events:
        x = X(day)
        y = Y(base)
        svg.append(f'  <circle cx="{x:.1f}" cy="{y:.1f}" r="5" fill="{INK}"/>')
        svg.append(f'  <text x="{x + dx:.1f}" y="{y + dy:.1f}" font-size="13" fill="{INK}" '
                   f'text-anchor="{anchor}">{label}</text>')

    # 透支结论
    svg.append(f'  <text x="{X(30):.1f}" y="{Y(-2.4) + 24:.1f}" font-size="13" font-weight="700" '
               f'fill="{DANGER}" text-anchor="end">透支 2.4 分钟：冻结发布，只留修复类变更</text>')

    # x 轴
    svg.append(f'  <line x1="{x0}" y1="{Y(-6):.1f}" x2="{x1}" y2="{Y(-6):.1f}" stroke="{GRID}" stroke-width="1"/>')
    for day in (0, 5, 10, 15, 20, 25, 30):
        svg.append(f'  <text x="{X(day):.1f}" y="{Y(-6) + 22:.1f}" font-size="12" fill="{MUTED}" '
                   f'text-anchor="middle">第 {day} 天</text>')
    svg.append(f'  <text x="{(x0 + x1) / 2:.0f}" y="{h - 18}" font-size="12" fill="{MUTED}" '
               f'text-anchor="middle">阶梯每下一级 = 一次故障吃掉的时间；越往后越陡，因为余量本来就不多</text>')
    svg.append("</svg>\n")
    return "".join(svg)


def main():
    (OUT / "sli-two-lenses.svg").write_text(sli_two_lenses(), encoding="utf-8")
    (OUT / "budget-timeline.svg").write_text(budget_timeline(), encoding="utf-8")
    print("wrote", OUT / "sli-two-lenses.svg")
    print("wrote", OUT / "budget-timeline.svg")


if __name__ == "__main__":
    main()
