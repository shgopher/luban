#!/usr/bin/env python3
"""生成 50.5 告警的两张静态图。

用法：python3 make-figures.py
输出：alert-pipeline.svg（告警链路与症状/原因分流）、noise-funnel.svg（17 条告警的去向）
数字来自 ../tools/examples/50.5-alerting 的实测（2026-12-09）。
"""
from pathlib import Path

HERE = Path(__file__).resolve().parent
FONT = "-apple-system, 'PingFang SC', 'Helvetica Neue', sans-serif"

ARROW = """<defs><marker id="ar" viewBox="0 0 10 10" refX="9" refY="5"
 markerWidth="7" markerHeight="7" orient="auto-start-reverse">
 <path d="M 0 0 L 10 5 L 0 10 z" fill="#6b7280"/></marker></defs>"""


def box(x, y, w, h, fill, stroke, rx=10):
    return (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{rx}" '
            f'fill="{fill}" stroke="{stroke}" stroke-width="1.5"/>')


def text(x, y, s, size=13, weight=400, fill="#111827", anchor="start"):
    return (f'<text x="{x}" y="{y}" font-size="{size}" font-weight="{weight}" '
            f'fill="{fill}" text-anchor="{anchor}">{s}</text>')


def pipeline():
    w, h = 1120, 640
    s = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w} {h}" role="img" '
         'aria-labelledby="t d">',
         '<title id="t">告警链路：症状进告警、原因进看板，经规则与 Alertmanager 后只叫该叫的人</title>',
         '<desc id="d">左起四段：信号源把用户可感知的症状（错误率、P99、成交率）送进告警，'
         '原因类信号（CPU、GC、单机磁盘）只上看板，只有不可逆的未来症状例外；'
         '规则段用窗口、for、从 SLO 反推的阈值把信号变成告警；'
         'Alertmanager 段做分组、抑制、带过期的静默与分级路由；'
         '最后按 P1 电话、P2 IM、P3 工单通知人，并配上 15 分钟能止血的 runbook。'
         '底部是判别句式。</desc>',
         f'<rect width="{w}" height="{h}" fill="#ffffff"/>', ARROW,
         text(40, 44, "告警链路：只有「用户已经在疼」的信号，才允许叫醒人", 21, 700),
         text(40, 70, "一条告警从指标到人，中间有四道闸门；任何一道写错，结果都是「该响的没响」或「不该响的响了」。", 13, 400, "#4b5563")]

    # 阶段标题
    stages = [(40, "① 信号"), (320, "② 规则"), (600, "③ Alertmanager"), (880, "④ 人")]
    for x, name in stages:
        s.append(text(x, 116, name, 15, 700, "#374151"))

    # 阶段 1：症状 vs 原因
    s.append(box(40, 130, 250, 78, "#ecfdf5", "#059669"))
    s.append(text(58, 156, "症状：用户已在受苦", 13, 700, "#065f46"))
    s.append(text(58, 178, "错误率 / P99 / 队列等待 / 成交率", 11.5, 400, "#065f46"))
    s.append(text(58, 197, "→ 进告警", 12, 700, "#047857"))

    s.append(box(40, 220, 250, 74, "#f3f4f6", "#9ca3af"))
    s.append(text(58, 246, "原因：可能马上受苦", 13, 700, "#374151"))
    s.append(text(58, 267, "CPU / GC / 单机磁盘 / 线程池", 11.5, 400, "#4b5563"))
    s.append(text(58, 285, "→ 上看板，挂在症状下", 12, 700, "#4b5563"))

    s.append(box(40, 308, 250, 74, "#fffbeb", "#d97706"))
    s.append(text(58, 334, "未来症状：越界不可逆", 13, 700, "#92400e"))
    s.append(text(58, 355, "磁盘写满 / 证书过期 / binlog 追不上", 11.5, 400, "#78350f"))
    s.append(text(58, 373, "→ 进告警，写「还剩多久」", 12, 700, "#b45309"))

    # 阶段 2：规则三旋钮
    s.append(box(320, 130, 240, 252, "#eef2ff", "#4f46e5"))
    s.append(text(338, 158, "三个旋钮决定误报/漏报", 13, 700, "#312e81"))
    rules = [("窗口", "≥ 4 × 抓取间隔", "15s 抓取 → 至少 1m"),
             ("for", "按燃烧速度", "P1 2–5m，P2 30m"),
             ("阈值", "从 SLO 反推", "99.9% → 1.44% / BR 14.4")]
    y = 182
    for name, line1, line2 in rules:
        s.append(text(338, y, name, 12.5, 700, "#3730a3"))
        s.append(text(378, y, line1, 12, 400, "#1e1b4b"))
        s.append(text(378, y + 18, line2, 11, 400, "#4c1d95"))
        y += 52
    s.append(text(338, 366, "多窗口：长窗看趋势，短窗确认还在烧", 10.8, 400, "#4338ca"))

    # 阶段 3：Alertmanager
    s.append(box(600, 130, 240, 252, "#fdf2f8", "#db2777"))
    s.append(text(618, 158, "四件套只管「怎么发」", 13, 700, "#831843"))
    items = [("分组", "同名 + 同故障域 → 1 条"),
             ("抑制", "上游挂了，下游静音"),
             ("静默", "必须带过期时间"),
             ("分级路由", "P1 电话，P3 工单")]
    y = 184
    for name, line in items:
        s.append(text(618, y, name, 12.5, 700, "#9d174d"))
        s.append(text(668, y, line, 11.2, 400, "#500724"))
        y += 44
    s.append(text(618, 362, "分流键：severity + 故障域", 11, 400, "#831843"))

    # 阶段 4：人 + runbook
    s.append(box(880, 130, 200, 118, "#eff6ff", "#2563eb"))
    s.append(text(898, 156, "按级别叫人", 13, 700, "#1e3a8a"))
    s.append(text(898, 180, "P0/P1 电话 + IM", 11.5, 400, "#1e40af"))
    s.append(text(898, 200, "P2 工作时间 IM", 11.5, 400, "#1e40af"))
    s.append(text(898, 220, "P3 工单 / 只看板", 11.5, 400, "#1e40af"))

    s.append(box(880, 262, 200, 120, "#fff7ed", "#ea580c"))
    s.append(text(898, 288, "runbook", 13, 700, "#9a3412"))
    s.append(text(898, 311, "含义 + 3 条查询", 11.2, 400, "#7c2d12"))
    s.append(text(898, 331, "止血动作（可退）", 11.2, 400, "#7c2d12"))
    s.append(text(898, 351, "owner / 升级路径", 11.2, 400, "#7c2d12"))
    s.append(text(898, 372, "标准：15 分钟止血", 11, 700, "#c2410c"))

    # 箭头
    for x1, x2, y in [(290, 318, 230), (560, 598, 230), (840, 878, 230)]:
        s.append(f'<line x1="{x1}" y1="{y}" x2="{x2}" y2="{y}" stroke="#6b7280" '
                 f'stroke-width="2" marker-end="url(#ar)"/>')

    # 底部：判别句式
    s.append(box(40, 404, 1040, 100, "#f9fafb", "#d1d5db"))
    s.append(text(60, 432, "判别句式（一句话决定该不该叫人）", 14, 700, "#111827"))
    s.append(text(60, 460, "「用户现在疼吗？」疼 → 症状，叫人    「用户快疼了吗？」快 → 未来症状，提前叫人", 12.5, 400, "#374151"))
    s.append(text(60, 484, "「这可能是疼的原因」→ 原因，上板；例外只有一种：越界后不可逆（磁盘写满、证书过期），此时原因就是未来症状。", 12.5, 400, "#374151"))

    # 底部：延迟与代价
    s.append(text(40, 540, "代价：窗口和 for 都会推迟发现。本机实测：注入 100% 错误 → 2 分 27 秒后 P1 落地（for: 2m + 求值对齐）。", 12.5, 400, "#4b5563"))
    s.append(text(40, 566, "一个反例：数据库挂了，12 条下游 P2 同时响；不抑制就要发 17 次通知，抑制后 3 次，但抑制范围写错会连异机房的真故障一起吞掉。", 12.5, 400, "#4b5563"))

    s.append('</svg>')
    (HERE / "alert-pipeline.svg").write_text("\n".join(s), encoding="utf-8")


def funnel():
    w, h = 1120, 500
    s = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w} {h}" role="img" '
         'aria-labelledby="t2 d2">',
         '<title id="t2">17 条告警的去向：分组 17→5，抑制 5→3，抑制写错反而 2 条但吞掉真故障</title>',
         '<desc id="d2">本机实测：一次数据库故障产生 17 条告警。分组键细到一条一个组时发 17 次通知；'
         '按 alertname 与 cluster 分组后发 5 次；加上抑制后发 3 次，12 条下游被抑制；'
         '抑制漏写 equal 时只发 2 次，但异机房一条真实的 P2 被吞掉。静默场景同样是 3 次通知、12 条被静默。</desc>',
         f'<rect width="{w}" height="{h}" fill="#ffffff"/>',
         text(40, 44, "17 条告警的去向：条数变少不等于变好", 21, 700),
         text(40, 70, "一次数据库故障，扇出 1 条根因 + 12 条下游 + 3 条副本 + 1 条异机房故障；数字为本机实测。", 13, 400, "#4b5563")]

    rows = [
        ("未治理：一条一个组", 17, "#ef4444", "17 次通知，值班被淹没"),
        ("分组：alertname + cluster", 5, "#f59e0b", "同名告警合并，下游仍各报各的"),
        ("分组 + 抑制（equal: cluster）", 3, "#10b981", "12 条下游被抑制，异机房照常发"),
        ("分组 + 静默（cluster=prod-a）", 3, "#0ea5e9", "12 条被静默，P1 与异机房照常发"),
        ("分组 + 抑制漏写 equal", 2, "#dc2626", "2 次通知，但异机房真故障被吞"),
    ]
    x0, maxw = 300, 640
    y = 120
    for name, n, color, note in rows:
        s.append(text(40, y + 18, name, 12.8, 700, "#374151"))
        bw = maxw * n / 17.0
        s.append(f'<rect x="{x0}" y="{y}" width="{bw:.0f}" height="30" rx="6" fill="{color}" opacity="0.92"/>')
        s.append(text(x0 + bw - 10, y + 21, str(n), 15, 700, "#ffffff", "end"))
        s.append(text(x0 + bw + 12, y + 21, note, 12, 400, "#4b5563"))
        y += 54

    s.append(box(40, 400, 1040, 78, "#fef2f2", "#fca5a5"))
    s.append(text(60, 428, "读法：先分组把「一个故障」还原成「一条消息」，再抑制把「下游依赖」压掉；", 13, 700, "#991b1b"))
    s.append(text(60, 452, "但抑制范围（equal）必须和故障域一致——少写一个 equal，异机房的真实 P2 就会被静默吞掉，通知更少，事故更大。", 13, 400, "#7f1d1d"))

    s.append('</svg>')
    (HERE / "noise-funnel.svg").write_text("\n".join(s), encoding="utf-8")


if __name__ == "__main__":
    pipeline()
    funnel()
    print("wrote alert-pipeline.svg, noise-funnel.svg")
