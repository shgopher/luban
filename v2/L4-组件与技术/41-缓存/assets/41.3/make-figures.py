#!/usr/bin/env python3
"""生成 41.3 的两张静态图（无第三方依赖）。

用法：python3 v2/L4-组件与技术/41-缓存/assets/41.3/make-figures.py

数字来源：tools/examples/41.3-cache-failures 与 41.3-redis-production 的真实输出：
- 穿透：10 万次请求，DB 100000 → 10000（加校验）→ 1000（加空值缓存）；
- 雪崩：1000 个 key、TTL 600s，不抖动最忙 10 秒桶 1000 个，抖动 ±10% 后 101 个 / 12 个桶；
- 击穿：200 并发，无保护回源 200 次；互斥重建与逻辑过期都只回源 1 次。
"""
from pathlib import Path

BG = "#fcfbf8"
INK = "#172033"
MUTED = "#667085"
GRID = "#e6e3da"
TEAL = "#0f766e"
WARN = "#b45309"
DANGER = "#b91c1c"
BLUE = "#1d4ed8"
FONT = "-apple-system, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif"

OUT = Path(__file__).resolve().parent


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


def three_failures():
    w, h = 1080, 640
    s = [head(w, h,
              "三种病，三种形状：区别只在「哪一段没被缓存挡住」",
              "正常情况请求先问缓存、问不到才回源数据库（DB）；三种故障是「漏到 DB 的东西」形状不同")]
    s.append('  <defs><marker id="a" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#b91c1c"/></marker>'
             '<marker id="b" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#b45309"/></marker>'
             '<marker id="c" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#1d4ed8"/></marker></defs>\n')

    # 顶部小图例：一条请求的路线
    s.append(f'  <text x="215" y="118" font-size="12" font-weight="600" fill="{MUTED}">请求</text>\n')
    s.append(f'  <text x="372" y="118" font-size="12" font-weight="600" fill="{MUTED}" text-anchor="middle">缓存</text>\n')
    s.append(f'  <text x="455" y="118" font-size="12" font-weight="600" fill="{MUTED}">数据库</text>\n')

    rows = [
        ("穿透", "查的东西根本不存在", DANGER, 150),
        ("击穿", "一个热 key 刚过期", WARN, 310),
        ("雪崩", "一批 key 同时失效", BLUE, 470),
    ]
    for name, tag, color, y in rows:
        s.append(f'  <rect x="40" y="{y}" width="1000" height="130" rx="12" fill="#ffffff" stroke="{GRID}" stroke-width="1.5"/>\n')
        s.append(f'  <text x="66" y="{y + 46}" font-size="20" font-weight="700" fill="{color}">{name}</text>\n')
        s.append(f'  <text x="66" y="{y + 72}" font-size="12" fill="{MUTED}">{tag}</text>\n')
        # 缓存这一竖带
        s.append(f'  <rect x="350" y="{y + 14}" width="44" height="102" fill="{GRID}" opacity="0.55"/>\n')

    # 穿透：稀疏、等权、一直在漏
    for i in range(4):
        yy = 150 + 26 + i * 24
        s.append(f'  <line x1="215" y1="{yy}" x2="452" y2="{yy}" stroke="{DANGER}" stroke-width="1.6" stroke-dasharray="6 4" marker-end="url(#a)"/>\n')
    for i, line in enumerate(["请求 id=-1、id=999999999：库里没有，缓存也就永远存不下来",
                              "每一条都 miss，全部落到 DB，而且每次都一样"]):
        s.append(f'  <text x="520" y="{150 + 58 + i * 22}" font-size="13" fill="{INK}">{line}</text>\n')

    # 击穿：所有并发挤成一条粗线
    s.append(f'  <line x1="215" y1="{310 + 65}" x2="452" y2="{310 + 65}" stroke="{WARN}" stroke-width="9" marker-end="url(#b)"/>\n')
    for i, line in enumerate(["200 个请求同一秒到达，缓存刚过期、全是 miss",
                              "5 万 QPS × 20ms 回源 ≈ 1000 个并发压在同一行"]):
        s.append(f'  <text x="520" y="{310 + 58 + i * 22}" font-size="13" fill="{INK}">{line}</text>\n')

    # 雪崩：一整批同时漏，密实的一排
    for i in range(9):
        yy = 470 + 32 + i * 9
        s.append(f'  <line x1="215" y1="{yy}" x2="452" y2="{yy}" stroke="{BLUE}" stroke-width="2" marker-end="url(#c)"/>\n')
    for i, line in enumerate(["发版时批量预热、全部 TTL=1800s，半小时后同一分钟集体到期",
                              "或 Redis 主从切换：整个缓存层不可用，全部读流量回源"]):
        s.append(f'  <text x="520" y="{470 + 58 + i * 22}" font-size="13" fill="{INK}">{line}</text>\n')

    s.append(f'  <text x="40" y="622" font-size="13" fill="{INK}">判据：缓存命中率下降、DB 读到的都是空 → 穿透；命中率只在某一刻掉、回源集中在一行 → 击穿；命中率整体掉或缓存直接报错 → 雪崩。</text>\n')
    s.append("</svg>\n")
    (OUT / "three-failures.svg").write_text("".join(s), encoding="utf-8")


def avalanche_timeline():
    w, h = 1080, 700
    x0, x1 = 150, 1000
    tmax = 180.0  # 时间轴：540s → 720s

    def X(t):
        return x0 + (x1 - x0) * t / tmax

    s = [head(w, h,
              "TTL 抖动：不减少回源总量，只把「同一秒」摊成「两分钟」",
              "1000 个 key、TTL 600s、抖动 ±10%（540–660s）。10 秒一个桶：不抖动时最忙一桶 1000 个，抖动后 101 个，摊到 12 个桶")]
    s.append('  <defs><marker id="d" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#667085"/></marker></defs>\n')

    ticks = [(0, "540s"), (30, "570s"), (60, "600s"), (90, "630s"), (120, "660s"), (180, "720s")]

    # 上：不抖动，600s 那一刻一个尖峰
    y1 = 320
    s.append(f'  <text x="60" y="146" font-size="17" font-weight="700" fill="{INK}">不抖动：1000 个 key 全在 600s 那一刻过期</text>\n')
    s.append(f'  <text x="60" y="170" font-size="12.5" fill="{MUTED}">DB 看到的是一条 1000 个请求的竖线：这批 key 的回源并发全叠在一秒里</text>\n')
    s.append(f'  <line x1="{x0}" y1="{y1}" x2="{x1}" y2="{y1}" stroke="{GRID}" stroke-width="2"/>\n')
    s.append(f'  <polygon points="{X(59)},{y1} {X(60)},{y1 - 110} {X(61)},{y1}" fill="{DANGER}"/>\n')
    s.append(f'  <text x="{X(60)}" y="{y1 - 122}" font-size="13" font-weight="700" fill="{DANGER}" text-anchor="middle">1000 个</text>\n')
    for t, lab in ticks:
        s.append(f'  <line x1="{X(t)}" y1="{y1}" x2="{X(t)}" y2="{y1 + 6}" stroke="{GRID}" stroke-width="2"/>\n')
        s.append(f'  <text x="{X(t)}" y="{y1 + 24}" font-size="12" fill="{MUTED}" text-anchor="middle">{lab}</text>\n')

    # 下：抖动，540–660 之间摊开
    y2 = 620
    s.append(f'  <text x="60" y="416" font-size="17" font-weight="700" fill="{INK}">抖动 ±10%：过期时刻落在 540–660s，摊到 12 个 10 秒桶</text>\n')
    s.append(f'  <text x="60" y="440" font-size="12.5" fill="{MUTED}">峰值从 1000 降到 101；代价是有 key 早 60 秒过期、有 key 晚 60 秒</text>\n')
    s.append(f'  <line x1="{x0}" y1="{y2}" x2="{x1}" y2="{y2}" stroke="{GRID}" stroke-width="2"/>\n')
    heights = [83, 86, 88, 92, 96, 101, 99, 95, 90, 84, 80, 74]
    bw = (x1 - x0) * 10 / tmax - 6
    for i, hh in enumerate(heights):
        t = i * 10
        s.append(f'  <rect x="{X(t)}" y="{y2 - hh}" width="{bw}" height="{hh}" fill="{TEAL}" opacity="0.75"/>\n')
    s.append(f'  <text x="{X(50)}" y="{y2 - 118}" font-size="13" font-weight="700" fill="{TEAL}" text-anchor="middle">最忙一桶 101 个</text>\n')
    for t, lab in ticks:
        s.append(f'  <line x1="{X(t)}" y1="{y2}" x2="{X(t)}" y2="{y2 + 6}" stroke="{GRID}" stroke-width="2"/>\n')
        s.append(f'  <text x="{X(t)}" y="{y2 + 24}" font-size="12" fill="{MUTED}" text-anchor="middle">{lab}</text>\n')

    s.append(f'  <text x="40" y="676" font-size="13" fill="{INK}">它治的是「一批 key 同刻失效」，治不了「一个热 key 的 5 万 QPS」——单个 key 抖到哪一秒，那一秒还是 5 万。</text>\n')
    s.append("</svg>\n")
    (OUT / "avalanche-timeline.svg").write_text("".join(s), encoding="utf-8")


if __name__ == "__main__":
    OUT.mkdir(parents=True, exist_ok=True)
    three_failures()
    avalanche_timeline()
    print("wrote", OUT / "three-failures.svg")
    print("wrote", OUT / "avalanche-timeline.svg")
