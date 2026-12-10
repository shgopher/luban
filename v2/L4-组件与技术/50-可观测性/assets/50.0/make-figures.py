#!/usr/bin/env python3
"""生成 50 章概论的地图：一条只能往下走的收窄路径。

用法：python3 make-figures.py
输出：chapter-map.svg

图里的数字与本机实跑同源（2026-12-09，tools/examples/50-overview）：
P99 2.35s、慢请求 3.3%、db.update 2284ms、wait_ms=2280。
"""
from pathlib import Path

HERE = Path(__file__).resolve().parent
FONT = "-apple-system, 'PingFang SC', 'Helvetica Neue', sans-serif"

P99 = "2.35s"
SLOW = "3.3%"
DB = "2284ms"
WAIT = "2280ms"

W, H = 1060, 700


def text(x, y, s, size=13, weight=400, fill="#111827", anchor="start", family=FONT):
    return (
        f'<text x="{x}" y="{y}" font-family="{family}" font-size="{size}" '
        f'font-weight="{weight}" fill="{fill}" text-anchor="{anchor}">{s}</text>'
    )


def box(x, y, w, h, fill, stroke, rx=10, dash=None):
    d = f' stroke-dasharray="{dash}"' if dash else ""
    return f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{rx}" fill="{fill}" stroke="{stroke}" stroke-width="1.5"{d}/>'


def arrow(x1, y1, x2, y2):
    return f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="#4b5563" stroke-width="2" marker-end="url(#arr)"/>'


parts = [
    f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" role="img" aria-labelledby="title desc">',
    '<title id="title">第 50 章地图：指标、链路、日志、剖析是一条只能往下走的收窄路径，SLO 决定停不停手</title>',
    '<desc id="desc">左侧是本次事故的四个数：P99 2.35 秒、慢请求 3.3%、db.update 2284 毫秒、wait_ms 2280。'
    '中间是从上到下的四层：指标 50.4 回答有没有事、多严重、几点起；链路 50.3 回答哪一笔、哪一跳；'
    '日志 50.2 回答为什么；剖析 50.8 回答哪一行代码。箭头标注每层把范围收窄到哪。'
    '右侧是成本轴：越往下越贵、越细、量越少。底部横条是 OTel 50.9 的四层契约，右边是 SLO 50.7 的两个出口：'
    '预算还有就继续发版，预算烧完就冻结变更。左上角红色框是先 grep 日志的错误起点。</desc>',
    '<defs><marker id="arr" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="#4b5563"/></marker>'
    '<marker id="arrRed" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="#b91c1c"/></marker></defs>',
    f'<rect width="{W}" height="{H}" fill="#ffffff"/>',
    text(40, 46, "第 50 章地图：一条只能往下走的收窄路径", 21, 700),
    text(40, 74, "先问「多少」，再问「哪一跳」，再问「为什么」，最后才问「哪一行」；SLO 决定停不停手。", 13, 400, "#4b5563"),
]

# 左侧：这次事故
parts += [
    box(40, 100, 250, 210, "#fef2f2", "#ef4444", 12),
    text(60, 130, "这次事故（本机复现）", 14, 700, "#991b1b"),
    text(60, 162, f"P99 = {P99}", 15, 700, "#7f1d1d"),
    text(60, 186, f"慢请求占比 = {SLOW}", 13, 400, "#7f1d1d"),
    text(60, 210, f"db.update = {DB}", 13, 400, "#7f1d1d"),
    text(60, 234, f"日志 wait_ms = {WAIT}", 13, 400, "#7f1d1d"),
    text(60, 266, "平均只有 148ms：", 12, 400, "#991b1b"),
    text(60, 286, "平均值把 3% 的长尾摊平了", 12, 400, "#991b1b"),
]

# 左下的错误起点
parts += [
    box(40, 330, 250, 150, "#fff7ed", "#f97316", 12, dash="6 4"),
    text(60, 360, "错误起点：先 grep 日志", 14, 700, "#9a3412"),
    text(60, 386, "50 请求/秒 × 4 行 ≈ 3.5GB/天", 12, 400, "#9a3412"),
    text(60, 408, "留 30 天 ≈ 104GB，全扫 ≈ 3.5 分钟", 12, 400, "#9a3412"),
    text(60, 430, "扫完你仍只能按时间猜是哪一笔", 12, 400, "#9a3412"),
    text(60, 458, "→ 等于直接跳到第 ③ 层，最贵", 12, 700, "#b91c1c"),
    f'<line x1="290" y1="400" x2="362" y2="345" stroke="#b91c1c" stroke-width="2" marker-end="url(#arrRed)"/>',
]

# 中间漏斗
cx, bw = 380, 330
layers = [
    ("① 指标 · 50.4", "有没有事 · 多严重 · 几点起", f"P99 {P99}，慢请求 {SLOW}", "#eef2ff", "#4f46e5", "#312e81"),
    ("② 链路 · 50.3", "哪一笔 · 哪一跳", "db.update 2284ms 占 97%", "#ecfdf5", "#059669", "#065f46"),
    ("③ 日志 · 50.2", "这一跳为什么慢", f"等 order_audit 行锁 {WAIT}", "#fffbeb", "#d97706", "#92400e"),
    ("④ 剖析 · 50.8", "CPU 花在哪个函数", "只在日志仍不够细时开启", "#fdf2f8", "#db2777", "#9d174d"),
]
y = 100
for i, (title, q, evidence, fill, stroke, dark) in enumerate(layers):
    parts += [
        box(cx, y, bw, 66, fill, stroke, 10),
        text(cx + 16, y + 26, title, 15, 700, dark),
        text(cx + 16, y + 48, q, 12.5, 400, dark),
        text(cx + bw - 14, y + 26, evidence, 11.5, 700, dark, "end"),
    ]
    if i < len(layers) - 1:
        parts += [
            arrow(cx + bw / 2, y + 68, cx + bw / 2, y + 100),
            text(cx + bw / 2 + 12, y + 90, ["收窄到服务", "收窄到调用", "收窄到原因"][i], 11.5, 400, "#6b7280"),
        ]
    y += 106

# 右侧成本轴
parts += [
    f'<line x1="770" y1="440" x2="770" y2="110" stroke="#9ca3af" stroke-width="1.5" marker-end="url(#arr)"/>',
    text(786, 400, "越往下：越贵", 12.5, 700, "#374151"),
    text(786, 422, "越细", 12.5, 700, "#374151"),
    text(786, 444, "量越少", 12.5, 700, "#374151"),
    text(786, 478, "指标：7×24 告警", 11.5, 400, "#6b7280"),
    text(786, 498, "日志：只留几天", 11.5, 400, "#6b7280"),
    box(742, 100, 290, 62, "#f8fafc", "#cbd5e1", 8),
    text(758, 126, "谁便宜谁先上", 13, 700, "#334155"),
    text(758, 148, "指标在写入前聚合，日志是原文", 11.5, 400, "#475569"),
]

# 底部 OTel 横条
parts += [
    box(40, 520, 620, 56, "#f1f5f9", "#64748b", 10),
    text(60, 544, "横向切面：OTel 50.9 —— 埋点分四层，换后端不改业务代码", 13.5, 700, "#334155"),
    text(60, 566, "它管「数据怎么出去」，不管「先看哪一个」", 11.5, 400, "#475569"),
]

# SLO 决策
parts += [
    box(680, 510, 340, 130, "#f5f3ff", "#7c3aed", 12),
    text(700, 538, "出口：SLO 50.7 错误预算", 13.5, 700, "#4c1d95"),
    text(700, 566, "预算还有 → 继续发版、继续冒险", 12.5, 400, "#5b21b6"),
    text(700, 590, "预算烧完 → 冻结变更、先修可靠性", 12.5, 400, "#5b21b6"),
    text(700, 618, "50.5 告警 / 50.6 看板把结论送出去", 11.5, 400, "#6d28d9"),
]

# 底部说明
parts += [
    text(40, 676, "顺序反了会怎样：先动手/先 grep，拿到的是「自洽但不对」的证据——CPU 正常、日志一堆超时，P99 却不动。", 12, 400, "#6b7280"),
]

parts.append("</svg>")
(HERE / "chapter-map.svg").write_text("\n".join(parts), encoding="utf-8")
print("wrote", HERE / "chapter-map.svg")
