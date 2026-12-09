#!/usr/bin/env python3
"""生成 50.6 看板设计的首屏布局图。

用法：python3 make-figures.py
输出：first-screen.svg
数字与 ../tools/examples/50.6-dashboard 的一次基线实测同源（2026-12-09）。
"""
from pathlib import Path

HERE = Path(__file__).resolve().parent
FONT = "-apple-system, 'PingFang SC', 'Helvetica Neue', sans-serif"

# 基线实测值：改这里后重新运行即可，正文与该图保持同源。
VALUES = {
    "budget": "96.95%",
    "budget_sub": "本月还剩 96.95% · 1 小时错误率 0.003%",
    "error": "0.003%",
    "error_sub": "阈值线 0.1%（SLO 99.9%）· 当前未越线",
    "change": "v3.2.1",
    "change_sub": "5 分钟前发布 · 发布后 /checkout 延迟未见台阶",
    "rps": "209.9 /s",
    "rps_sub": "三实例合计 · 未超过容量线",
    "lat": "23 / 70 / 87 ms",
    "lat_sub": "P50 / P95 / P99 · 长尾未见双峰",
    "pool": "86.5%",
    "pool_sub": "上限 100 · 已越过 85% 预警线 1.5 个点",
}


def text(x, y, s, size=13, weight=400, fill="#111827", anchor="start"):
    return (f'<text x="{x}" y="{y}" font-size="{size}" font-weight="{weight}" '
            f'fill="{fill}" text-anchor="{anchor}">{s}</text>')


def panel(x, y, w, h, num, title, value, sub, decision, accent):
    return f"""
<g>
  <rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="#ffffff" stroke="#d1d5db" stroke-width="1.5"/>
  <rect x="{x}" y="{y}" width="5" height="{h}" rx="2.5" fill="{accent}"/>
  <circle cx="{x + 30}" cy="{y + 30}" r="13" fill="{accent}" opacity="0.14"/>
  {text(x + 30, y + 35, num, 13, 700, accent, "middle")}
  {text(x + 52, y + 35, title, 14, 700, "#111827")}
  {text(x + 24, y + 84, value, 26, 700, "#111827")}
  {text(x + 24, y + 112, sub, 11.5, 400, "#4b5563")}
  <line x1="{x + 24}" y1="{y + 132}" x2="{x + w - 24}" y2="{y + 132}" stroke="#e5e7eb"/>
  {text(x + 24, y + 154, decision, 11.5, 600, "#374151")}
</g>"""


def main():
    w, h = 1200, 760
    s = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w} {h}" role="img" aria-labelledby="t d">',
         '<title id="t">值班首屏六格：按决策顺序排列，左上结论、中上目标差、右上变更，下一行 RED 与饱和度</title>',
         '<desc id="d">六块面板：错误预算剩余 96.95%、错误率 0.003% 与 0.1% 阈值线、最近变更 v3.2.1 发布于 5 分钟前、'
         '入口流量 209.9 每秒、延迟 P50/P95/P99 为 23/70/87 毫秒、数据库连接池饱和度 86.5%。'
         '每块面板下方标注它回答的决策；布局对应排障顺序：先看结论，再看与目标的差，再看最近的变量，最后看 RED 与饱和度。</desc>',
         f'<rect width="{w}" height="{h}" fill="#f9fafb"/>',
         text(48, 54, "值班首屏：布局不是审美，是决策顺序", 21, 700),
         text(48, 82, "30 秒内回答四个问题：是不是我们的问题、影响多大、从几点开始、刚才改了什么。", 13, 400, "#4b5563"),
         text(1152, 54, "截图同源：2026-12-09 本机实测", 11, 400, "#6b7280", "end")]

    gap = 24
    pw, ph = 352, 196
    x0, y0 = 48, 112

    panels = [
        ("1", "错误预算剩余", VALUES["budget"], VALUES["budget_sub"], "决策 ①：今天还能不能烧？", "#059669"),
        ("2", "结算错误率（5m）vs SLO 线", VALUES["error"], VALUES["error_sub"], "决策 ②：越过 SLO 线了吗？", "#dc2626"),
        ("3", "最近变更", VALUES["change"], VALUES["change_sub"], "决策 ③：刚才改了什么？", "#d97706"),
        ("4", "入口流量 RPS", VALUES["rps"], VALUES["rps_sub"], "决策 ④：流量是否异常？", "#2563eb"),
        ("5", "延迟 P50 / P95 / P99", VALUES["lat"], VALUES["lat_sub"], "决策 ⑤：慢在长尾还是整体？", "#7c3aed"),
        ("6", "数据库连接池饱和度", VALUES["pool"], VALUES["pool_sub"], "决策 ⑥：资源会不会先撑爆？", "#0891b2"),
    ]
    for i, (num, title, value, sub, decision, accent) in enumerate(panels):
        col, row = i % 3, i // 3
        s.append(panel(x0 + col * (pw + gap), y0 + row * (ph + gap),
                       pw, ph, num, title, value, sub, decision, accent))

    # 底部：决策顺序箭头
    s.append('<defs><marker id="ar" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#6b7280"/></marker></defs>')
    y = 580
    s.append(text(48, y, "阅读顺序（也是排障顺序）", 13, 700, "#374151"))
    steps = ["结论：还能不能烧", "与目标的差：越线没有", "最近的变量：改了什么", "RED + 饱和：用户与资源"]
    x = 48
    for i, st in enumerate(steps):
        bw = 232 if i < 3 else 300
        s.append(f'<rect x="{x}" y="{y + 18}" width="{bw}" height="46" rx="8" fill="#ffffff" stroke="#9ca3af"/>')
        s.append(text(x + 14, y + 47, st, 12.5, 600, "#111827"))
        if i < 3:
            s.append(f'<line x1="{x + bw + 6}" y1="{y + 41}" x2="{x + bw + 28}" y2="{y + 41}" stroke="#6b7280" marker-end="url(#ar)"/>')
        x += bw + 36

    s.append(text(48, 690, "为什么只有六格：一屏超过六块，异常信号被稀释；每块至少一条查询，214 格一次刷新 = 214 次查询（本机串行 886ms，六格 22ms）。", 11.5, 400, "#6b7280"))
    s.append(text(48, 714, "为什么原因类指标不进来：CPU、GC、磁盘只是可能的原因，用户还没疼；它们挂在服务详情 / 资源详情里供下钻。", 11.5, 400, "#6b7280"))
    s.append('</svg>')
    (HERE / "first-screen.svg").write_text("\n".join(s), encoding="utf-8")
    print("wrote", HERE / "first-screen.svg")


if __name__ == "__main__":
    main()
