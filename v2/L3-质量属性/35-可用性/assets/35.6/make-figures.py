#!/usr/bin/env python3
"""生成 35.6 的两张静态图（无第三方依赖，数字全部来自真实输出）。

用法：
    cd tools/examples/35.6-circuit-breaker && go run . -csv > buckets.csv
    python3 v2/L3-质量属性/35-可用性/assets/35.6/make-figures.py

输入：tools/examples/35.6-circuit-breaker/buckets.csv（200 QPS 仿真的 100ms 分桶）
     与 `go run .` 第 ① 段的状态迁移时间点。
输出：assets/35.6/breaker-states.svg、assets/35.6/detect-timeline.svg
"""
import csv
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
REPO = HERE.parents[4]
BUCKETS = REPO / "tools/examples/35.6-circuit-breaker/buckets.csv"


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''



# ---------------- 图零：请求路径上的位置 ----------------

def request_path():
    w, h = 1000, 460
    s = [head(w, h,
              "六个手段在一条请求路径上各占一个位置",
              "熔断在出口（决定打不打下游），降级在返回路径（决定用户看到什么）；位置反了，两个都失效")]

    top = [
        (30, 120, "用户请求", "入口", MUTED),
        (180, 120, "限流", "35.7 入口", BLUE),
        (330, 120, "隔离池", "35.8 资源", BLUE),
        (480, 150, "超时 + 重试", "35.5 单次调用", BLUE),
        (660, 120, "熔断", "本节 · 出口", DANGER),
        (810, 150, "下游服务", "被调用方", MUTED),
    ]
    y = 140
    bh = 76
    for i, (x, bw, name, note, color) in enumerate(top):
        fill = color if color != MUTED else "#475467"
        s.append(f'  <rect x="{x}" y="{y}" width="{bw}" height="{bh}" rx="10" fill="{fill}" opacity="0.10"/>')
        s.append(f'  <rect x="{x}" y="{y}" width="{bw}" height="{bh}" rx="10" fill="none" stroke="{fill}" stroke-width="1.8"/>')
        s.append(f'  <text x="{x + bw / 2}" y="{y + 32}" font-size="16" font-weight="700" fill="{fill}" text-anchor="middle">{name}</text>')
        s.append(f'  <text x="{x + bw / 2}" y="{y + 55}" font-size="11" fill="{MUTED}" text-anchor="middle">{note}</text>')
        if i < len(top) - 1:
            nx = top[i + 1][0]
            s.append(f'  <line x1="{x + bw}" y1="{y + bh / 2}" x2="{nx - 4}" y2="{y + bh / 2}" stroke="{MUTED}" stroke-width="1.8" marker-end="url(#arrow)"/>')

    # 失败路径：熔断 -> 降级 -> 返回
    s.append(f'  <line x1="720" y1="{y + bh}" x2="720" y2="318" stroke="{DANGER}" stroke-width="2" stroke-dasharray="6 4" marker-end="url(#arrow-red)"/>')
    s.append(f'  <text x="734" y="292" font-size="12" font-weight="600" fill="{DANGER}">拒绝 / 超时 / 5xx</text>')

    s.append(f'  <rect x="610" y="322" width="220" height="76" rx="10" fill="{TEAL}" opacity="0.12"/>')
    s.append(f'  <rect x="610" y="322" width="220" height="76" rx="10" fill="none" stroke="{TEAL}" stroke-width="1.8"/>')
    s.append(f'  <text x="720" y="354" font-size="16" font-weight="700" fill="{TEAL}" text-anchor="middle">降级</text>')
    s.append(f'  <text x="720" y="377" font-size="11" fill="{MUTED}" text-anchor="middle">本节 · 返回路径</text>')

    s.append(f'  <line x1="830" y1="360" x2="900" y2="360" stroke="{TEAL}" stroke-width="1.8" marker-end="url(#arrow-teal)"/>')
    s.append(f'  <text x="865" y="346" font-size="11" fill="{MUTED}" text-anchor="middle">返回用户</text>')
    s.append(f'  <rect x="900" y="322" width="70" height="76" rx="10" fill="{TEAL}" opacity="0.06"/>')
    s.append(f'  <rect x="900" y="322" width="70" height="76" rx="10" fill="none" stroke="{TEAL}" stroke-width="1.4" stroke-dasharray="4 4"/>')
    s.append(f'  <text x="935" y="355" font-size="12" fill="{TEAL}" text-anchor="middle">带标记</text>')
    s.append(f'  <text x="935" y="373" font-size="11" fill="{MUTED}" text-anchor="middle">的响应</text>')

    s.append(f'''  <defs>
    <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M 0 0 L 10 5 L 0 10 z" fill="{MUTED}"/></marker>
    <marker id="arrow-red" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M 0 0 L 10 5 L 0 10 z" fill="{DANGER}"/></marker>
    <marker id="arrow-teal" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M 0 0 L 10 5 L 0 10 z" fill="{TEAL}"/></marker>
  </defs>
''')

    s.append(f'  <text x="30" y="438" font-size="13" fill="{MUTED}">读法：真实请求先过入口的限流和隔离，出站时被超时 / 重试包住，每次调用前问一次熔断；一旦拒绝或失败，降级决定返回缓存、默认值还是明确失败。</text>')
    s.append("</svg>\n")
    return "".join(s)

# ---------------- 图一：三态机 ----------------

def breaker_states():
    w, h = 1000, 480
    s = [head(w, h,
              "三态熔断器：什么时候停止、什么时候试探、什么时候恢复",
              "每个箭头上的条件都对应一个必须显式配置的参数；缺一个，状态就会卡住或抖动")]

    boxes = {
        "closed": (70, 160, 220, 100, TEAL, "全部放行\n正常统计成功 / 失败"),
        "open": (390, 160, 220, 100, DANGER, "全部 0ms 快速失败\n不统计"),
        "half": (710, 160, 220, 100, AMBER, "只放 1 个探测\n只统计探测结果"),
    }
    for name, (x, y, bw, bh, color, note) in boxes.items():
        s.append(f'  <rect x="{x}" y="{y}" width="{bw}" height="{bh}" rx="14" fill="{color}" opacity="0.12"/>')
        s.append(f'  <rect x="{x}" y="{y}" width="{bw}" height="{bh}" rx="14" fill="none" stroke="{color}" stroke-width="2"/>')
        cx = x + bw / 2
        s.append(f'  <text x="{cx}" y="{y + 40}" font-size="22" font-weight="700" fill="{color}" text-anchor="middle">{name}</text>')
        for i, line in enumerate(note.split("\n")):
            s.append(f'  <text x="{cx}" y="{y + 66 + i * 18}" font-size="13" fill="{INK}" text-anchor="middle">{line}</text>')

    for color in (TEAL, DANGER, AMBER):
        s.append(f'''  <defs><marker id="a-{color[1:]}" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">
    <path d="M 0 0 L 10 5 L 0 10 z" fill="{color}"/></marker></defs>
''')

    # closed -> open（上方直线）
    s.append(f'  <line x1="290" y1="205" x2="382" y2="205" stroke="{DANGER}" stroke-width="2" marker-end="url(#a-{DANGER[1:]})"/>')
    s.append(f'  <text x="336" y="192" font-size="12" font-weight="600" fill="{DANGER}" text-anchor="middle">失败率 ≥ 50%</text>')
    s.append(f'  <text x="336" y="232" font-size="11" fill="{MUTED}" text-anchor="middle">且样本 ≥ 20</text>')

    # open -> half（下方直线）
    s.append(f'  <line x1="610" y1="225" x2="702" y2="225" stroke="{AMBER}" stroke-width="2" marker-end="url(#a-{AMBER[1:]})"/>')
    s.append(f'  <text x="656" y="252" font-size="11" fill="{MUTED}" text-anchor="middle">打开 1s 后</text>')
    s.append(f'  <text x="656" y="266" font-size="11" fill="{MUTED}" text-anchor="middle">放 1 个探测</text>')

    # half -> open（上方回环，绕开 open->half）
    s.append(f'  <path d="M 760 160 Q 700 92 602 160" fill="none" stroke="{DANGER}" stroke-width="2" stroke-dasharray="6 5" marker-end="url(#a-{DANGER[1:]})"/>')
    s.append(f'  <text x="676" y="84" font-size="12" font-weight="600" fill="{DANGER}" text-anchor="middle">任一探测失败 → 重新计时</text>')

    # half -> closed（下方大弧）
    s.append(f'  <path d="M 800 260 Q 500 390 280 260" fill="none" stroke="{TEAL}" stroke-width="2" marker-end="url(#a-{TEAL[1:]})"/>')
    s.append(f'  <text x="540" y="352" font-size="12" font-weight="600" fill="{TEAL}" text-anchor="middle">连续 3 次探测成功 → 闭合</text>')
    s.append(f'  <text x="540" y="370" font-size="11" fill="{MUTED}" text-anchor="middle">闭合时清空旧窗口，再走慢启动</text>')

    # 参数卡片
    s.append(f'  <rect x="70" y="398" width="860" height="58" rx="10" fill="#ffffff" stroke="{GRID}"/>')
    s.append(f'  <text x="90" y="421" font-size="14" font-weight="700" fill="{INK}">五个必配参数（缺一个就出问题）</text>')
    s.append(f'  <text x="90" y="443" font-size="13" fill="{MUTED}">统计窗口 1s　·　最小请求数 20　·　失败率阈值 50%　·　打开时长 1s　·　半开探测 3 次成功</text>')
    s.append("</svg>\n")
    return "".join(s)


# ---------------- 图二：检测时间线 ----------------

def detect_timeline():
    rows = []
    with BUCKETS.open(encoding="utf-8") as f:
        for r in csv.DictReader(f):
            rows.append({k: int(v) for k, v in r.items()})

    w, h = 1000, 520
    x0, x1 = 90, 950
    y0, y1 = 150, 380
    max_q = max(r["forwarded"] + r["rejected"] + 0 for r in rows) or 20
    n = len(rows)
    bw = (x1 - x0) / n

    def X(ms):
        return x0 + (ms / 10000.0) * (x1 - x0)

    def Y(v):
        return y1 - (v / max_q) * (y1 - y0)

    s = [head(w, h,
              "200 QPS 下注入 4 秒故障：熔断 2495ms 打开，6505ms 才完全恢复",
              "每根柱子 = 100ms 内的请求去向；红色 = 打到下游并失败，黄色 = 0ms 快速失败，蓝色 = 正常成功")]

    # 故障窗口底色
    s.append(f'  <rect x="{X(2000):.1f}" y="{y0}" width="{X(6000) - X(2000):.1f}" height="{y1 - y0}" fill="{DANGER}" opacity="0.06"/>')
    s.append(f'  <text x="{X(4000):.1f}" y="{y0 - 12}" font-size="13" fill="{DANGER}" text-anchor="middle">下游故障窗口 2s–6s</text>')

    # 网格
    for ms in range(0, 10001, 1000):
        s.append(f'  <line x1="{X(ms):.1f}" y1="{y0}" x2="{X(ms):.1f}" y2="{y1}" stroke="{GRID}" stroke-width="1"/>')
        s.append(f'  <text x="{X(ms):.1f}" y="{y1 + 22}" font-size="12" fill="{MUTED}" text-anchor="middle">{ms // 1000}s</text>')
    for v in (0, max_q // 2, max_q):
        s.append(f'  <line x1="{x0}" y1="{Y(v):.1f}" x2="{x1}" y2="{Y(v):.1f}" stroke="{GRID}" stroke-width="1"/>')
        s.append(f'  <text x="{x0 - 10}" y="{Y(v) + 4:.1f}" font-size="12" fill="{MUTED}" text-anchor="end">{v}</text>')
    s.append(f'  <text x="{x0 - 42}" y="{y0 - 12}" font-size="12" fill="{MUTED}">请求数/100ms</text>')

    # 堆叠柱：成功 / 失败 / 拒绝
    for i, r in enumerate(rows):
        fwd, rej, fail = r["forwarded"], r["rejected"], r["downstream_fail"]
        healthy = fwd - fail
        x = x0 + i * bw
        base = y1

        # 自下而上：成功（蓝）、失败（红）、拒绝（黄）
        yh = Y(healthy)
        if healthy:
            s.append(f'  <rect x="{x + 0.6:.1f}" y="{yh:.1f}" width="{bw - 1.2:.1f}" height="{y1 - yh:.1f}" fill="{BLUE}" opacity="0.85"/>')
        if fail:
            yf = Y(healthy + fail)
            s.append(f'  <rect x="{x + 0.6:.1f}" y="{yf:.1f}" width="{bw - 1.2:.1f}" height="{Y(healthy) - yf:.1f}" fill="{DANGER}" opacity="0.9"/>')
        if rej:
            yr = Y(healthy + fail + rej)
            s.append(f'  <rect x="{x + 0.6:.1f}" y="{yr:.1f}" width="{bw - 1.2:.1f}" height="{Y(healthy + fail) - yr:.1f}" fill="{AMBER}" opacity="0.9"/>')

    # 状态迁移标记
    marks = [
        (2495, "→open", DANGER, 0, "middle", 28),
        (6495, "half-open", AMBER, -6, "end", 46),
        (6505, "→closed", TEAL, 8, "start", 28),
    ]
    for ms, label, color, dx, anchor, dy in marks:
        s.append(f'  <line x1="{X(ms):.1f}" y1="{y0 - 8}" x2="{X(ms):.1f}" y2="{y1}" stroke="{color}" stroke-width="1.6" stroke-dasharray="5 4"/>')
        s.append(f'  <text x="{X(ms) + dx:.1f}" y="{y0 - dy}" font-size="12" font-weight="700" fill="{color}" text-anchor="{anchor}">{label} @ {ms}ms</text>')

    # 图例
    lx, ly = x0, 440
    for label, color in (("正常成功", BLUE), ("下游失败（300ms 超时）", DANGER), ("快速失败（0ms）", AMBER)):
        s.append(f'  <rect x="{lx}" y="{ly}" width="12" height="12" fill="{color}" rx="2"/>')
        s.append(f'  <text x="{lx + 18}" y="{ly + 11}" font-size="13" fill="{INK}">{label}</text>')
        lx += 220
    s.append(f'  <text x="{x0}" y="{ly + 34}" font-size="13" fill="{MUTED}">读法：2.0s–2.495s 的 100 个请求是“检测学费”；之后每 1s 只放 1 个探测；6.0s 下游恢复后还要等 495ms 才轮到探测。</text>')
    s.append("</svg>\n")
    return "".join(s)


if __name__ == "__main__":
    (HERE / "request-path.svg").write_text(request_path(), encoding="utf-8")
    (HERE / "breaker-states.svg").write_text(breaker_states(), encoding="utf-8")
    (HERE / "detect-timeline.svg").write_text(detect_timeline(), encoding="utf-8")
    print("wrote breaker-states.svg, detect-timeline.svg")
