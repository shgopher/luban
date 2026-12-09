#!/usr/bin/env python3
"""生成 34.2 的两张静态图（无第三方依赖，数字与正文、示例输出一致）。

用法：python3 assets/34.2/make-figures.py
输出：assets/34.2/queue-structure.svg、assets/34.2/merged-queue.svg

数字来源：tools/examples/34.2-modeling（go run . 的真实输出）。
- 单请求：W = Wq + Ws；
- 4 台机器、320 QPS、每台 80%、S=10ms：各自排队 Wq=40.0ms，共享队列 Wq=7.46ms。
"""
from pathlib import Path

BG = "#fcfbf8"
INK = "#172033"
MUTED = "#667085"
GRID = "#e6e3da"
TEAL = "#0f766e"
AMBER = "#b45309"
BLUE = "#1d4ed8"
FONT = "-apple-system, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif"

OUT = Path(__file__).resolve().parent


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="80" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


def queue_structure():
    w, h = 960, 470
    svg = [head(w, h,
                "请求在排队系统里待多久：W = Wq + Ws",
                "上面是结构（到达 → 队列 → c 个服务台 → 离开），下面是同一个请求的时间轴")]
    # ---- 上半：结构 ----
    y = 150
    # 到达箭头
    svg.append(f'  <text x="40" y="{y - 20}" font-size="13" fill="{MUTED}">请求到达 λ</text>')
    for i in range(4):
        yy = y + 8 + i * 26
        svg.append(f'  <line x1="40" y1="{yy}" x2="120" y2="{yy}" stroke="{TEAL}" stroke-width="2" marker-end="url(#a)"/>')
    svg.append('  <defs><marker id="a" markerWidth="8" markerHeight="8" refX="6" refY="3" orient="auto">'
               f'<path d="M0,0 L6,3 L0,6 z" fill="{TEAL}"/></marker></defs>')
    # 队列区
    svg.append(f'  <rect x="130" y="{y - 6}" width="300" height="150" rx="10" fill="none" stroke="{GRID}" stroke-width="2"/>')
    svg.append(f'  <text x="145" y="{y + 14}" font-size="13" fill="{MUTED}">等待区（队列，长度 K）</text>')
    for i in range(4):
        x = 150 + i * 64
        svg.append(f'  <rect x="{x}" y="{y + 30}" width="48" height="48" rx="6" fill="{AMBER}" opacity="0.14" stroke="{AMBER}"/>')
        svg.append(f'  <text x="{x + 24}" y="{y + 60}" font-size="18" fill="{AMBER}" text-anchor="middle">人</text>')
    svg.append(f'  <text x="150" y="{y + 106}" font-size="13" fill="{AMBER}">排队时间 Wq：取决于利用率 ρ 和波动</text>')
    # 服务台
    svg.append(f'  <text x="470" y="{y + 14}" font-size="13" fill="{MUTED}">c 个服务台</text>')
    for i in range(3):
        yy = y + 24 + i * 38
        svg.append(f'  <rect x="470" y="{yy}" width="86" height="30" rx="6" fill="{TEAL}" opacity="0.12" stroke="{TEAL}"/>')
        svg.append(f'  <text x="513" y="{yy + 20}" font-size="13" fill="{TEAL}" text-anchor="middle">服务台 {i + 1}</text>')
    svg.append(f'  <line x1="430" y1="{y + 54}" x2="466" y2="{y + 54}" stroke="{TEAL}" stroke-width="2" marker-end="url(#a)"/>')
    # 离开箭头
    for i in range(3):
        yy = y + 24 + i * 38
        svg.append(f'  <line x1="556" y1="{yy + 15}" x2="640" y2="{yy + 15}" stroke="{MUTED}" stroke-width="1.5" marker-end="url(#b)"/>')
    svg.append('  <defs><marker id="b" markerWidth="8" markerHeight="8" refX="6" refY="3" orient="auto">'
               f'<path d="M0,0 L6,3 L0,6 z" fill="{MUTED}"/></marker></defs>')
    svg.append(f'  <text x="648" y="{y + 58}" font-size="13" fill="{MUTED}">离开（完成）</text>')
    svg.append(f'  <text x="648" y="{y + 80}" font-size="13" fill="{MUTED}">吞吐 X = 每秒完成数</text>')

    # ---- 下半：时间轴 ----
    ty = 370
    x0, t1, t2 = 120, 360, 700
    svg.append(f'  <line x1="80" y1="{ty}" x2="880" y2="{ty}" stroke="{INK}" stroke-width="2" marker-end="url(#c)"/>')
    svg.append('  <defs><marker id="c" markerWidth="10" markerHeight="10" refX="8" refY="4" orient="auto">'
               f'<path d="M0,0 L8,4 L0,8 z" fill="{INK}"/></marker></defs>')
    svg.append(f'  <text x="880" y="{ty + 24}" font-size="12" fill="{MUTED}" text-anchor="end">时间</text>')

    # 等待段
    svg.append(f'  <rect x="{x0}" y="{ty - 34}" width="{t1 - x0}" height="34" fill="{AMBER}" opacity="0.22"/>')
    svg.append(f'  <rect x="{t1}" y="{ty - 34}" width="{t2 - t1}" height="34" fill="{TEAL}" opacity="0.22"/>')
    svg.append(f'  <line x1="{x0}" y1="{ty - 44}" x2="{x0}" y2="{ty + 10}" stroke="{INK}" stroke-width="2"/>')
    svg.append(f'  <text x="{x0}" y="{ty + 28}" font-size="12" fill="{INK}" text-anchor="middle">到达</text>')
    svg.append(f'  <line x1="{t1}" y1="{ty - 44}" x2="{t1}" y2="{ty + 10}" stroke="{INK}" stroke-width="2" stroke-dasharray="4 4"/>')
    svg.append(f'  <text x="{t1}" y="{ty + 28}" font-size="12" fill="{INK}" text-anchor="middle">开始被处理</text>')
    svg.append(f'  <line x1="{t2}" y1="{ty - 44}" x2="{t2}" y2="{ty + 10}" stroke="{INK}" stroke-width="2"/>')
    svg.append(f'  <text x="{t2}" y="{ty + 28}" font-size="12" fill="{INK}" text-anchor="middle">完成</text>')

    svg.append(f'  <text x="{(x0 + t1) / 2}" y="{ty - 46}" font-size="14" fill="{AMBER}" text-anchor="middle">Wq 排队</text>')
    svg.append(f'  <text x="{(t1 + t2) / 2}" y="{ty - 46}" font-size="14" fill="{TEAL}" text-anchor="middle">Ws 服务</text>')
    # W 括线
    svg.append(f'  <path d="M{x0} {ty + 52} L{x0} {ty + 64} L{t2} {ty + 64} L{t2} {ty + 52}" fill="none" stroke="{BLUE}" stroke-width="1.5"/>')
    svg.append(f'  <text x="{(x0 + t2) / 2}" y="{ty + 84}" font-size="14" fill="{BLUE}" text-anchor="middle">W = 停留时间（监控上的「平均延迟」就是它）</text>')

    svg.append("</svg>\n")
    (OUT / "queue-structure.svg").write_text("\n".join(svg), encoding="utf-8")


def merged_queue():
    w, h = 960, 470
    svg = [head(w, h,
                "同样的 4 台机器：各自排队 40ms，共享队列 7.46ms",
                "总吞吐 320 QPS、每台利用率 80%、S=10ms；差别只在「空闲的服务台能不能接别人的积压」")]

    def panel(x, title, subtitle, color):
        svg.append(f'  <rect x="{x}" y="110" width="400" height="330" rx="12" fill="#ffffff" stroke="{GRID}" stroke-width="1.5"/>')
        svg.append(f'  <text x="{x + 20}" y="142" font-size="17" font-weight="600" fill="{color}">{title}</text>')
        svg.append(f'  <text x="{x + 20}" y="166" font-size="13" fill="{MUTED}">{subtitle}</text>')

    # 左：各自排队
    panel(40, "各自排队：4 个 M/M/1", "每个 worker 一个队列，自己的队自己排", AMBER)
    for i in range(4):
        cx = 70 + i * 92
        svg.append(f'  <rect x="{cx}" y="190" width="70" height="90" rx="8" fill="{AMBER}" opacity="0.08" stroke="{AMBER}"/>')
        lengths = [3, 0, 4, 1]
        for j in range(lengths[i]):
            svg.append(f'  <rect x="{cx + 14}" y="{198 + j * 20}" width="42" height="14" rx="3" fill="{AMBER}" opacity="0.5"/>')
        if lengths[i] == 0:
            svg.append(f'  <text x="{cx + 35}" y="238" font-size="12" fill="{MUTED}" text-anchor="middle">空闲</text>')
        svg.append(f'  <text x="{cx + 35}" y="298" font-size="12" fill="{MUTED}" text-anchor="middle">worker {i + 1}</text>')
    svg.append(f'  <text x="70" y="340" font-size="13" fill="{INK}">第 2 台空闲，但第 3 台的队不能过去</text>')
    svg.append(f'  <text x="70" y="392" font-size="26" font-weight="700" fill="{AMBER}">Wq = 40.0ms</text>')
    svg.append(f'  <text x="70" y="418" font-size="12" fill="{MUTED}">4 个独立 M/M/1，每个 80 QPS、ρ=0.8</text>')

    # 右：共享队列
    panel(520, "共享队列：1 个 M/M/4", "一个大蛇形队，谁空了谁接下一个", TEAL)
    svg.append(f'  <text x="550" y="184" font-size="12" fill="{MUTED}">公共队列</text>')
    svg.append(f'  <rect x="550" y="192" width="90" height="120" rx="8" fill="{TEAL}" opacity="0.08" stroke="{TEAL}"/>')
    for j in range(5):
        svg.append(f'  <rect x="564" y="{200 + j * 21}" width="62" height="15" rx="3" fill="{TEAL}" opacity="0.45"/>')
    for i in range(4):
        yy = 192 + (i % 2) * 50
        xx = 700 + (i // 2) * 108
        svg.append(f'  <rect x="{xx}" y="{yy}" width="86" height="34" rx="6" fill="{TEAL}" opacity="0.16" stroke="{TEAL}"/>')
        svg.append(f'  <text x="{xx + 43}" y="{yy + 22}" font-size="12" fill="{TEAL}" text-anchor="middle">服务台 {i + 1}</text>')
        svg.append(f'  <line x1="642" y1="{yy + 17}" x2="{xx - 4}" y2="{yy + 17}" stroke="{TEAL}" stroke-width="1.5"/>')
    svg.append(f'  <text x="550" y="336" font-size="13" fill="{INK}">空闲的台立刻接走队头，不浪费</text>')
    svg.append(f'  <text x="550" y="392" font-size="26" font-weight="700" fill="{TEAL}">Wq = 7.46ms</text>')
    svg.append(f'  <text x="550" y="418" font-size="12" fill="{MUTED}">1 个 M/M/4，总 320 QPS、ρ=0.8</text>')

    svg.append(f'  <text x="40" y="464" font-size="13" fill="{MUTED}">同样的机器、同样的总利用率：只把「各自排队」换成「共享队列」，Wq 降到 1/5.4。</text>')
    svg.append("</svg>\n")
    (OUT / "merged-queue.svg").write_text("\n".join(svg), encoding="utf-8")


if __name__ == "__main__":
    OUT.mkdir(parents=True, exist_ok=True)
    queue_structure()
    merged_queue()
    print("wrote", OUT / "queue-structure.svg")
    print("wrote", OUT / "merged-queue.svg")
