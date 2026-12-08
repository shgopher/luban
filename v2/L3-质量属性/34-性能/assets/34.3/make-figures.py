#!/usr/bin/env python3
"""生成 34.3 的火焰图解剖示意图。

数据是下面 FOLDED 里的折叠栈（root;child;leaf count），合计 1000 个样本。
图的宽度全部由 count 算出，改数据重跑即可；正文里贴的是同一组折叠行。
"""
from pathlib import Path
from xml.sax.saxutils import escape

TOTAL = 1000
FOLDED = [
    ("main.handleOrder;decodeJSON;json.Unmarshal", 140, "#0f766e"),
    ("main.handleOrder;db.Query;driver.readRows", 460, "#b45309"),
    ("main.handleOrder;renderTpl;html/template.Execute", 100, "#7c3aed"),
    ("main.handleOrder;runtime.mallocgc", 60, "#64748b"),
    ("runtime.netpoll;runtime.epollwait", 60, "#94a3b8"),
    ("bg.refresh;sync.(*Mutex).Lock", 180, "#be123c"),
]

W, H = 960, 690
LEFT, RIGHT = 110, 900
SCALE = (RIGHT - LEFT) / TOTAL
BG = "#fcfbf8"
INK = "#172033"
MUTED = "#667085"
GRID = "#e6e3da"
ROW_H = 34
GAP = 3


def rect(x, y, w, h, fill, label, sub=None):
    out = [f'  <rect x="{x:.1f}" y="{y}" width="{w:.1f}" height="{h}" rx="3" fill="{fill}" opacity="0.9"/>']
    if w > 70:
        out.append(f'  <text x="{x + 8:.1f}" y="{y + 17}" font-size="12.5" fill="#ffffff" font-weight="600">{escape(label)}</text>')
        if sub:
            out.append(f'  <text x="{x + 8:.1f}" y="{y + 31}" font-size="11" fill="#ffffff" opacity="0.85">{escape(sub)}</text>')
    return "\n".join(out)


svg = [
    f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" font-family="-apple-system, \'PingFang SC\', \'Hiragino Sans GB\', \'Microsoft YaHei\', sans-serif">',
    f'  <rect width="{W}" height="{H}" fill="{BG}"/>',
    f'  <text x="40" y="48" font-size="26" font-weight="700" fill="{INK}">火焰图的宽度是样本占比，不是时间轴</text>',
    f'  <text x="40" y="76" font-size="14" fill="{MUTED}">同一组折叠数据（合计 1000 个样本）画出来的图；横轴 460 就表示 460 个样本落在该栈上</text>',
    f'  <text x="{LEFT}" y="112" font-size="13" fill="{INK}">纵轴 = 调用深度；最上面是叶子——采样时真正在执行的那一帧</text>',
    f'  <rect x="600" y="99" width="12" height="12" rx="2" fill="#94a3b8"/>',
    f'  <text x="618" y="110" font-size="12" fill="{MUTED}">灰块：runtime.netpoll / epollwait 60</text>',
]

Y_BASE = 300
rows = [
    (0, 0, 760, "#334155", "main.handleOrder", "760 个样本（76%）"),
    (0, 760, 60, "#334155", "runtime.netpoll", "60"),
    (0, 820, 180, "#334155", "bg.refresh", "180"),
    (1, 0, 140, "#0f766e", "decodeJSON", "140"),
    (1, 140, 460, "#b45309", "db.Query", "460 = 46%"),
    (1, 600, 100, "#7c3aed", "renderTpl", "100"),
    (1, 700, 60, "#64748b", "runtime.mallocgc", "60"),
    (1, 760, 60, "#94a3b8", "runtime.epollwait", "60"),
    (1, 820, 180, "#be123c", "sync.(*Mutex).Lock", "180"),
    (2, 0, 140, "#5eead4", "json.Unmarshal", None),
    (2, 140, 460, "#fed7aa", "driver.readRows", None),
    (2, 600, 100, "#ddd6fe", "html/template.Execute", None),
]
for depth, start, count, fill, label, sub in rows:
    y = Y_BASE - (depth + 1) * (ROW_H + GAP)
    x = LEFT + start * SCALE
    w = count * SCALE
    if fill in ("#5eead4", "#fed7aa", "#ddd6fe"):
        svg.append(f'  <rect x="{x:.1f}" y="{y}" width="{w:.1f}" height="{ROW_H}" rx="3" fill="{fill}"/>')
        svg.append(f'  <text x="{x + 8:.1f}" y="{y + 22}" font-size="12.5" fill="#172033" font-weight="600">{escape(label)}</text>')
    else:
        svg.append(rect(x, y, w, ROW_H, fill, label, sub))

# 左侧深度刻度
for depth in range(3):
    y = Y_BASE - (depth + 1) * (ROW_H + GAP) + 22
    svg.append(f'  <text x="{LEFT - 14}" y="{y}" font-size="12" fill="{MUTED}" text-anchor="end">深度 {depth}</text>')

# 坐标轴
svg.append(f'  <line x1="{LEFT}" y1="{Y_BASE}" x2="{RIGHT}" y2="{Y_BASE}" stroke="{INK}" stroke-width="1.6"/>')
svg.append(f'  <text x="{(LEFT + RIGHT) / 2}" y="{Y_BASE + 32}" font-size="13" fill="{INK}" text-anchor="middle">横轴 = 聚合后的样本数（满宽 1000 个样本）</text>')
svg.append(f'  <text x="{(LEFT + RIGHT) / 2}" y="{Y_BASE + 55}" font-size="13" fill="{MUTED}" text-anchor="middle">db.Query 的宽度 460/1000 = 46%，表示 46% 的样本里有这一帧；左邻右舍没有先后含义</text>')

# 下半部分：三种形状
svg.append(f'  <line x1="40" y1="408" x2="920" y2="408" stroke="{GRID}" stroke-width="1"/>')
svg.append(f'  <text x="40" y="438" font-size="17" font-weight="700" fill="{INK}">三种形状，三种下一步</text>')

mini = [
    (70, "宽平顶", "单个函数占 60% 以上 → CPU-bound 热点", [
        (1, 0, 100, "#b45309", "hotHash"),
        (0, 0, 100, "#334155", "handleOrder"),
    ]),
    (380, "高瘦塔", "深递归 / 层层框架 → 栈与拦截器开销", [
        (3, 0, 55, "#7c3aed", "reflect.Value.Call"),
        (2, 0, 65, "#7c3aed", "interceptor"),
        (1, 0, 80, "#334155", "handler"),
        (0, 0, 90, "#334155", "entry"),
    ]),
    (690, "中间断层", "栈缺符号或在等 IO → 补符号 / 换 off-CPU", [
        (2, 0, 50, "#94a3b8", "[unknown]"),
        (1, 0, 85, "#334155", "handleOrder"),
        (0, 0, 100, "#334155", "entry"),
    ]),
]
for x0, name, note, shape in mini:
    svg.append(f'  <text x="{x0}" y="474" font-size="14" font-weight="700" fill="{INK}">{escape(name)}</text>')
    svg.append(f'  <text x="{x0}" y="496" font-size="11.5" fill="{MUTED}">{escape(note)}</text>')
    for depth, start, count, fill, label in shape:
        w = count * 1.7
        y = 648 - (depth + 1) * 23
        svg.append(f'  <rect x="{x0 + start * 1.7:.1f}" y="{y}" width="{w:.1f}" height="20" rx="2" fill="{fill}" opacity="0.9"/>')
        if w > 60:
            svg.append(f'  <text x="{x0 + start * 1.7 + 5:.1f}" y="{y + 14}" font-size="10.5" fill="#fff">{escape(label)}</text>')
    svg.append(f'  <line x1="{x0}" y1="{668}" x2="{x0 + 170}" y2="{668}" stroke="{INK}" stroke-width="1"/>')

svg.append("</svg>")

out = Path(__file__).with_name("flame-anatomy.svg")
out.write_text("\n".join(svg), encoding="utf-8")
print(f"wrote {out} ({out.stat().st_size} bytes)")
