#!/usr/bin/env python3
"""生成第 34 章概论的地图（无第三方依赖）。

用法：python3 assets/34.0/make-figures.py
输出：assets/34.0/chapter-map.svg

图里的节号、问题、交付物都来自 v2/L3-质量属性/34-性能/0-概论.md；
这是一张静态结构图（顺序 + 三个检查口），不做动画。
"""
from pathlib import Path

BG = "#fcfbf8"
INK = "#172033"
MUTED = "#667085"
GRID = "#dedbd2"
TEAL = "#0f766e"
TEAL_BG = "#e8f3f1"
WARN = "#b45309"
WARN_BG = "#fbf1e4"
FONT = "-apple-system, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif"


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="27" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


def step_box(x, y, w, h, index, section, question, deliverable, accent=TEAL, fill=TEAL_BG):
    return f'''  <rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{fill}" stroke="{accent}" stroke-width="1.6"/>
  <text x="{x + 18}" y="{y + 28}" font-size="17" font-weight="700" fill="{accent}">{index}  {section}</text>
  <text x="{x + 18}" y="{y + 52}" font-size="14" fill="{INK}">{question}</text>
  <text x="{x + 18}" y="{y + 74}" font-size="13" fill="{MUTED}">{deliverable}</text>
'''


def arrow(x1, y1, x2, y2, color=TEAL, dash=False):
    d = ' stroke-dasharray="6 5"' if dash else ""
    return (f'  <line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" stroke-width="2"{d}/>\n'
            f'  <path d="M{x2 - 6} {y2 - 6} L{x2} {y2} L{x2 - 6} {y2 + 6}" fill="none" stroke="{color}" stroke-width="2"/>\n')


def main():
    w, h = 1020, 720
    svg = [head(w, h,
                "第 34 章：一条不能颠倒的顺序",
                "每一步都回答上一步留下的问题；顺序反了，工具越多，错得越自信")]

    # 左列：四步主链
    x, bw, bh = 50, 410, 92
    steps = [
        ("①", "量准 · 34.1 性能指标", "用户到底等了多久？能扛多少？", "交付：P99、拐点、利用率"),
        ("②", "算清 · 34.2 性能建模", "理论上限多少？哪个资源先饱和？", "交付：资源清单 + 排队公式"),
        ("③", "找到 · 34.3 性能分析方法", "时间花在哪一段、哪个函数？", "交付：USE/RED + 火焰图"),
        ("④", "动手 · 34.4 优化手段", "这类瓶颈，该用哪一种手段？", "交付：症状 → 手段映射"),
    ]
    ys = [110, 232, 354, 476]
    for (idx, sec, q, d), y in zip(steps, ys):
        svg.append(step_box(x, y, bw, bh, idx, sec, q, d))
    for i in range(3):
        y1, y2 = ys[i] + bh, ys[i + 1]
        svg.append(arrow(x + bw // 2, y1 + 6, x + bw // 2, y2 - 6))
    for y, note in ((ys[0] + bh - 12, "有了数，才配公式"),
                    (ys[1] + bh - 12, "有了上限，才找函数"),
                    (ys[2] + bh - 12, "定到函数，才挑手段")):
        svg.append(f'  <text x="{x + bw - 16}" y="{y}" font-size="12.5" fill="{MUTED}" text-anchor="end">{note}</text>')

    # 右侧：动手之后的三条路
    rx, rw, rh = 600, 350, 86
    rights = [
        ("⑤ 验证 · 34.5 性能测试", "压测报的数字，像不像真流量？", "闭环会少发，容量会虚高"),
        ("⑥ 避坑 · 34.6 性能反模式", "这份收益，代价转给了谁？", "下游、下一次请求、下一个人"),
        ("⑦ 分流 · 34.7 多级分流", "能不能在单点之前逐级减掉？", "省下的容量 > 新增的复杂度"),
    ]
    rys = [132, 296, 460]
    svg.append(f'  <text x="{rx}" y="{108}" font-size="14" font-weight="700" fill="{WARN}">④ 之后的三件事：不是下一步，是三个检查口</text>')
    for (title, q, d), y in zip(rights, rys):
        svg.append(step_box(rx, y, rw, rh, "", title, q, d, accent=WARN, fill=WARN_BG))

    # 从 ④ 到右侧的虚线总线
    bus_x = 540
    svg.append(f'  <line x1="{x + bw}" y1="{ys[3] + bh // 2}" x2="{bus_x}" y2="{ys[3] + bh // 2}" stroke="{WARN}" stroke-width="2" stroke-dasharray="6 5"/>')
    svg.append(f'  <line x1="{bus_x}" y1="{ys[3] + bh // 2}" x2="{bus_x}" y2="{rys[0] + rh // 2}" stroke="{WARN}" stroke-width="2" stroke-dasharray="6 5"/>')
    for y in rys:
        svg.append(arrow(bus_x, y + rh // 2, rx - 6, y + rh // 2, color=WARN, dash=True))
    svg.append(f'  <text x="{bus_x + 10}" y="{ys[3] + bh // 2 - 12}" font-size="12.5" fill="{WARN}">改完</text>')

    # 反馈不是回路箭头（会和 ④→⑤ 的线打架），写成 ⑤ 下面的一行提醒
    svg.append(f'  <text x="{rx}" y="{rys[0] + rh + 22}" font-size="12.5" fill="{MUTED}">压测数字和模型对不上：回到 ①② 重算，别在 ③④ 上找补</text>')

    # 底部结论
    svg.append(f'  <rect x="50" y="{h - 128}" width="900" height="84" rx="8" fill="#fff" stroke="{GRID}" stroke-width="1.2"/>')
    svg.append(f'  <text x="70" y="{h - 96}" font-size="15" font-weight="700" fill="{INK}">顺序反了会怎样</text>')
    svg.append(f'  <text x="70" y="{h - 70}" font-size="13.5" fill="{MUTED}">没量准就动手 = 优化不忙的资源；没算清就扩容 = 加了机器还排队；不看代价 = 成本转给下游或下一次请求。</text>')
    svg.append("</svg>\n")

    out = Path(__file__).resolve().parent
    (out / "chapter-map.svg").write_text("".join(svg), encoding="utf-8")
    print("wrote", out / "chapter-map.svg")


if __name__ == "__main__":
    main()
