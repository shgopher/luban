#!/usr/bin/env python3
"""生成 35.9 的两张静态图（无第三方依赖，数字全部来自示例区真实输出）。

用法：
    cd tools/examples/35.9-failover && go run . -demo=lease
    python3 v2/L3-质量属性/35-可用性/assets/35.9/make-figures.py

输出：assets/35.9/failover-timeline.svg、assets/35.9/double-write-window.svg
"""
from pathlib import Path

BG = "#fcfbf8"
INK = "#172033"
MUTED = "#667085"
GRID = "#e6e3da"
TEAL = "#0f766e"
AMBER = "#b45309"
DANGER = "#b91c1c"
BLUE = "#1d4ed8"
FONT = "-apple-system, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif"

HERE = Path(__file__).resolve().parent


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


def failover_timeline():
    w, h = 1120, 560
    x0, x1 = 80, 1060
    end = 7000.0

    def X(t):
        return x0 + (x1 - x0) * t / end

    s = [head(w, h,
              "一次换主的 7 秒：检测、判决、执行怎么分段",
              "租约 4000ms / 每 1000ms 续租 / 探测 500ms × 连续 3 次失败 / 旧主时钟慢 800ms；收敛在 7 秒之外，不在图内")]
    # 阶段条
    segs = [
        (0, 2500, "正常续租", GRID, MUTED, True),
        (2500, 4000, "T_detect 1.5s", BLUE, BLUE, True),
        (4000, 6000, "T_decide 2.0s（等租约到期）", AMBER, AMBER, True),
        (6000, 6250, "", TEAL, TEAL, False),
        (6250, 6800, "", DANGER, DANGER, False),
    ]
    y = 118
    for a, b, label, fill, color, show in segs:
        s.append(f'  <rect x="{X(a):.1f}" y="{y}" width="{X(b) - X(a):.1f}" height="54" fill="{fill}" opacity="0.15"/>')
        s.append(f'  <rect x="{X(a):.1f}" y="{y}" width="{X(b) - X(a):.1f}" height="54" fill="none" stroke="{color}" stroke-opacity="0.45"/>')
        if show:
            s.append(f'  <text x="{(X(a) + X(b)) / 2:.1f}" y="{y + 32}" font-size="13" font-weight="700" fill="{color}" text-anchor="middle">{label}</text>')

    # 短阶段用图例说明，避免文字挤在一起
    lx, ly = 80, y + 86
    s.append(f'  <rect x="{lx}" y="{ly - 10}" width="10" height="10" rx="2" fill="{TEAL}"/>')
    s.append(f'  <text x="{lx + 16}" y="{ly}" font-size="12" fill="{INK}">T_act 0.25s：摘流量、选主、拉起</text>')
    s.append(f'  <rect x="{lx + 250}" y="{ly - 10}" width="10" height="10" rx="2" fill="{DANGER}"/>')
    s.append(f'  <text x="{lx + 266}" y="{ly}" font-size="12" fill="{INK}">重叠约 0.55s（实测 520ms）：旧主还在写</text>')

    # 时间轴与刻度
    ty = 300
    s.append(f'  <line x1="{x0}" y1="{ty}" x2="{x1}" y2="{ty}" stroke="{GRID}" stroke-width="2"/>')
    for t in range(0, 7001, 1000):
        s.append(f'  <line x1="{X(t):.1f}" y1="{ty}" x2="{X(t):.1f}" y2="{ty + 6}" stroke="{MUTED}"/>')
        s.append(f'  <text x="{X(t):.1f}" y="{ty + 24}" font-size="12" fill="{MUTED}" text-anchor="middle">{t // 1000}s</text>')

    # 关键事件：只画点，文字统一放一行，防止互相压住
    events = [(2000, MUTED), (2500, DANGER), (4000, BLUE), (6000, AMBER), (6250, TEAL), (6800, DANGER)]
    for t, color in events:
        s.append(f'  <line x1="{X(t):.1f}" y1="{y + 100}" x2="{X(t):.1f}" y2="{ty}" stroke="{color}" stroke-width="1.2" stroke-dasharray="4 4" opacity="0.7"/>')
        s.append(f'  <circle cx="{X(t):.1f}" cy="{ty}" r="4.5" fill="{color}"/>')
    s.append(f'  <text x="{x0}" y="{ty + 52}" font-size="13" fill="{INK}">')
    s.append(f'    <tspan fill="{MUTED}">2.0s 最后续租</tspan> → <tspan fill="{DANGER}">2.5s 分区</tspan> → '
             f'<tspan fill="{BLUE}">4.0s 判失联</tspan> → <tspan fill="{AMBER}">6.0s 租约到期</tspan> → '
             f'<tspan fill="{TEAL}">6.25s 新主可写</tspan> → <tspan fill="{DANGER}">6.8s 旧主停写</tspan></text>')

    # 两条泳道
    ly = 400
    s.append(f'  <text x="40" y="{ly + 18}" font-size="13" font-weight="600" fill="{INK}">旧主</text>')
    s.append(f'  <text x="40" y="{ly + 66}" font-size="13" font-weight="600" fill="{INK}">新主</text>')
    s.append(f'  <rect x="{X(0):.1f}" y="{ly}" width="{X(6800) - X(0):.1f}" height="24" rx="4" fill="{DANGER}" opacity="0.18"/>')
    s.append(f'  <text x="{X(3400):.1f}" y="{ly + 17}" font-size="12" fill="{DANGER}">一直在写；它不知道有人接管</text>')
    s.append(f'  <rect x="{X(6250):.1f}" y="{ly + 48}" width="{X(7000) - X(6250):.1f}" height="24" rx="4" fill="{TEAL}" opacity="0.2"/>')
    s.append(f'  <text x="{X(6625):.1f}" y="{ly + 65}" font-size="12" fill="{TEAL}" text-anchor="middle">新主可写</text>')
    s.append(f'  <line x1="{X(6250):.1f}" y1="{ly + 24}" x2="{X(6250):.1f}" y2="{ly + 48}" stroke="{TEAL}" stroke-width="1.5"/>')
    s.append(f'  <rect x="{X(6250):.1f}" y="{ly + 24}" width="{X(6800) - X(6250):.1f}" height="16" fill="{DANGER}" opacity="0.28"/>')
    s.append(f'  <text x="{X(6525):.1f}" y="{ly + 37}" font-size="11" fill="{DANGER}" text-anchor="middle">fencing 拒绝</text>')

    s.append(f'  <text x="40" y="{h - 18}" font-size="13" fill="{MUTED}">读法：检测 1.5s 只占五分之一；之后又等 2.0s 到租约到期，从分区算起共 3.5s。最后 0.55s 是旧主还认为自己在位的窗口，fencing 让这段窗口里的写入失败，而不是让窗口消失。</text>')
    s.append("</svg>\n")
    return "".join(s)


def double_write_window():
    w, h = 1000, 480
    s = [head(w, h,
              "四条切换路线：省下的 2 秒，用多少条双写换",
              "同一组故障参数下的仿真结果；双写窗口 = 旧主写入被存储接受的时长，双写 = 被接受的条数")]
    rows = [
        ("只探测，不等租约", 2520, 102, 0, 1750, DANGER),
        ("等租约 4000ms", 520, 22, 0, 3750, AMBER),
        ("等租约 + fencing", 0, 0, 22, 3750, TEAL),
        ("缩租约 2000ms + fencing", 0, 0, 22, 1750, TEAL),
    ]
    maxv = 2600.0
    bx, bw = 340, 380
    y = 130
    for name, window, double, rejected, delay, color in rows:
        s.append(f'  <text x="40" y="{y + 22}" font-size="15" font-weight="600" fill="{INK}">{name}</text>')
        s.append(f'  <text x="40" y="{y + 44}" font-size="12" fill="{MUTED}">新主可写延迟 {delay}ms</text>')
        tw = bw * window / maxv
        s.append(f'  <rect x="{bx}" y="{y}" width="{bw}" height="26" rx="4" fill="{GRID}"/>')
        if window:
            s.append(f'  <rect x="{bx}" y="{y}" width="{tw:.1f}" height="26" rx="4" fill="{color}"/>')
            s.append(f'  <text x="{bx + tw + 10:.1f}" y="{y + 18}" font-size="12" fill="{color}">{window}ms · 双写 {double} 条</text>')
        else:
            s.append(f'  <text x="{bx + 10}" y="{y + 18}" font-size="12" fill="{TEAL}">双写窗口 0ms · 旧主写入被拒 {rejected} 条</text>')
        y += 76

    s.append(f'  <line x1="{bx}" y1="{y - 16}" x2="{bx + bw}" y2="{y - 16}" stroke="{GRID}"/>')
    for v in (0, 1000, 2000, 2500):
        xx = bx + bw * v / maxv
        s.append(f'  <line x1="{xx:.1f}" y1="{y - 16}" x2="{xx:.1f}" y2="{y - 10}" stroke="{MUTED}"/>')
        s.append(f'  <text x="{xx:.1f}" y="{y + 4}" font-size="11" fill="{MUTED}" text-anchor="middle">{v}ms</text>')
    s.append(f'  <text x="40" y="{h - 18}" font-size="13" fill="{MUTED}">读法：等租约把双写窗口从 2520ms 压到 520ms，但那 520ms 里的 22 条写入仍被接受；fencing 不缩短双主窗口，只是让这 22 条写在存储侧失败。</text>')
    s.append("</svg>\n")
    return "".join(s)


if __name__ == "__main__":
    (HERE / "failover-timeline.svg").write_text(failover_timeline(), encoding="utf-8")
    (HERE / "double-write-window.svg").write_text(double_write_window(), encoding="utf-8")
    print("written:", HERE / "failover-timeline.svg", HERE / "double-write-window.svg")
