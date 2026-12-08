#!/usr/bin/env python3
"""生成 35.10 的两张静态图（无第三方依赖）。

用法：
    python3 v2/L3-质量属性/35-可用性/assets/35.10/make-figures.py

输出：
    assets/35.10/two-chains.svg      现象链 / 原因链的分工
    assets/35.10/risk-matrix.svg     严重 × 概率 的九宫格、致命红线与样例落点

图里的数字来自 tools/examples/35.10-fmea 的真实输出，不给示意值。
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
  <defs>
    <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
      <path d="M 0 0 L 10 5 L 0 10 z" fill="{MUTED}"/>
    </marker>
    <marker id="arrow-red" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
      <path d="M 0 0 L 10 5 L 0 10 z" fill="{DANGER}"/>
    </marker>
  </defs>
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


def box(s, x, y, w, h, color, title, lines, note=None):
    s.append(f'  <rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{color}" opacity="0.10"/>')
    s.append(f'  <rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="none" stroke="{color}" stroke-width="1.8"/>')
    s.append(f'  <text x="{x + 16}" y="{y + 26}" font-size="13" font-weight="600" fill="{color}">{title}</text>')
    for i, line in enumerate(lines):
        s.append(f'  <text x="{x + 16}" y="{y + 52 + i * 21}" font-size="14" fill="{INK}">{line}</text>')
    if note:
        s.append(f'  <text x="{x + 16}" y="{y + h - 14}" font-size="11" fill="{MUTED}">{note}</text>')


def two_chains():
    w, h = 1000, 560
    s = [head(w, h,
              "一行故障模式，拆成两条链来填",
              "现象链决定「多严重」，原因链决定「多大概率、怎么检测、怎么处理」")]

    # 链 A：现象 -> 影响 -> 严重程度
    s.append(f'  <text x="40" y="126" font-size="15" font-weight="700" fill="{TEAL}">链 A · 现象链（第 1–4 列）</text>')
    s.append(f'  <text x="40" y="148" font-size="12" fill="{MUTED}">同一个现象，不管谁造成的，对用户的影响都一样</text>')
    box(s, 40, 166, 230, 110, TEAL, "故障模式（只写现象 + 数字）", ["MySQL 响应 > 5 秒"])
    box(s, 320, 166, 230, 110, TEAL, "故障影响（给比例）", ["60% 用户登录缓慢"])
    box(s, 600, 166, 250, 110, TEAL, "严重程度（定档）", ["高：30%–70% 用户受影响"],
        "功能点重要 × 范围 × 受损")
    s.append(f'  <line x1="270" y1="221" x2="314" y2="221" stroke="{MUTED}" stroke-width="1.8" marker-end="url(#arrow)"/>')
    s.append(f'  <line x1="550" y1="221" x2="594" y2="221" stroke="{MUTED}" stroke-width="1.8" marker-end="url(#arrow)"/>')

    # 链 B：原因 -> 概率 / 检测 / 措施
    s.append(f'  <text x="40" y="330" font-size="15" font-weight="700" fill="{AMBER}">链 B · 原因链（第 5 列，以及第 6、8–11 列）</text>')
    s.append(f'  <text x="40" y="352" font-size="12" fill="{MUTED}">原因一换，概率、检测手段、处理动作全换；所以原因必须单列</text>')
    box(s, 40, 376, 230, 120, AMBER, "故障原因（不混进现象）",
        ["缺索引 / 慢查询", "磁盘坏道", "主库单点"], None)
    box(s, 320, 376, 230, 120, AMBER, "故障概率（高 / 中 / 低）",
        ["缺索引：中", "坏道：随年限升高", "单点：低但一次全挂"], None)
    box(s, 600, 376, 250, 120, AMBER, "检测 + 措施",
        ["慢查询日志 → 加索引", "磁盘检查 → 换盘", "备机 + 自动切换"], None)
    s.append(f'  <line x1="270" y1="436" x2="314" y2="436" stroke="{MUTED}" stroke-width="1.8" marker-end="url(#arrow)"/>')
    s.append(f'  <line x1="550" y1="436" x2="594" y2="436" stroke="{MUTED}" stroke-width="1.8" marker-end="url(#arrow)"/>')

    # 两条链之间的连接说明：同一现象可以由不同原因造成
    s.append(f'  <text x="40" y="296" font-size="12" fill="{DANGER}">↓ 同一种现象，可能由不同原因造成；所以「严重程度」按现象填，「概率和措施」按原因填</text>')
    s.append(f'  <line x1="40" y1="306" x2="300" y2="306" stroke="{DANGER}" stroke-width="1.2" stroke-dasharray="5 4" opacity="0.5"/>')

    # 右侧提示
    s.append(f'  <rect x="880" y="166" width="80" height="330" rx="10" fill="{BLUE}" opacity="0.06"/>')
    s.append(f'  <text x="920" y="330" font-size="12" fill="{BLUE}" text-anchor="middle" transform="rotate(-90 920 330)">先横着填现象链，再竖着补原因链</text>')
    s.append('</svg>\n')
    (HERE / "two-chains.svg").write_text("".join(s), encoding="utf-8")


def risk_matrix():
    w, h = 1000, 520
    s = [head(w, h,
              "乘法用来排序，致命项要靠红线兜底",
              "同一格分数相同；「致命 × 低」那格有 5 分，只按分数排就会被排到后面")]

    # 网格：x 是概率 低/中/高，y 是严重 致命/高/中/低/无
    x0, y0 = 170, 118
    cw, ch = 200, 62
    probs = ["低", "中", "高"]
    sevs = ["致命", "高", "中", "低", "无"]
    weights = {"致命": 5, "高": 4, "中": 3, "低": 2, "无": 1}
    pweight = {"低": 1, "中": 2, "高": 3}

    for j, p in enumerate(probs):
        s.append(f'  <text x="{x0 + j * cw + cw / 2}" y="104" font-size="14" font-weight="700" fill="{INK}" text-anchor="middle">概率 {p}（{pweight[p]}）</text>')

    for i, sev in enumerate(sevs):
        s.append(f'  <text x="{x0 - 16}" y="{y0 + i * ch + 37}" font-size="14" font-weight="700" fill="{INK}" text-anchor="end">{sev}（{weights[sev]}）</text>')
        for j, p in enumerate(probs):
            score = weights[sev] * pweight[p]
            if score >= 8:
                fill, ink = DANGER, DANGER
            elif score >= 5:
                fill, ink = AMBER, AMBER
            else:
                fill, ink = TEAL, MUTED
            s.append(f'  <rect x="{x0 + j * cw}" y="{y0 + i * ch}" width="{cw}" height="{ch}" fill="{fill}" opacity="0.08" stroke="{GRID}" stroke-width="1"/>')
            s.append(f'  <text x="{x0 + (j + 1) * cw - 12}" y="{y0 + i * ch + 18}" font-size="12" font-weight="700" fill="{ink}" text-anchor="end">{score}</text>')

    # 致命红线
    s.append(f'  <rect x="{x0 - 4}" y="{y0 - 4}" width="{3 * cw + 8}" height="{ch + 8}" fill="none" stroke="{DANGER}" stroke-width="2.4" stroke-dasharray="8 5"/>')
    s.append(f'  <text x="{x0 + 3 * cw + 14}" y="{y0 + 34}" font-size="12" font-weight="700" fill="{DANGER}">致命红线</text>')
    s.append(f'  <text x="{x0 + 3 * cw + 14}" y="{y0 + 52}" font-size="11" fill="{DANGER}">≥ 70% 用户受影响</text>')

    # 样例点：圆点在格子左侧，标签向右，分数在右上角
    points = [
        ("MySQL 主库宕机", "致命", "中"),
        ("MySQL 响应 > 5 秒", "高", "中"),
        ("MC 单机故障", "中", "中"),
        ("单线中断", "致命", "低"),
        ("MySQL 断电", "中", "低"),
    ]
    for name, sev, p in points:
        i = sevs.index(sev)
        j = probs.index(p)
        cx = x0 + j * cw + 22
        cy = y0 + i * ch + 38
        s.append(f'  <circle cx="{cx}" cy="{cy}" r="6" fill="{BG}" stroke="{BLUE}" stroke-width="2"/>')
        s.append(f'  <text x="{cx + 11}" y="{cy + 4}" font-size="11" fill="{BLUE}">{name}</text>')

    s.append(f'  <text x="40" y="470" font-size="12" fill="{MUTED}">分数只用来排先后；红线是评审时的强制提问：这条有没有措施，或者有没有人签字接受。</text>')
    s.append(f'  <text x="40" y="492" font-size="12" fill="{MUTED}">没有红线时，「单线中断」5 分会排在「缓存单点」6 分后面，先修缓存、留全站单点。</text>')
    s.append('</svg>\n')
    (HERE / "risk-matrix.svg").write_text("".join(s), encoding="utf-8")


if __name__ == "__main__":
    HERE.mkdir(parents=True, exist_ok=True)
    two_chains()
    risk_matrix()
    print("wrote", HERE / "two-chains.svg")
    print("wrote", HERE / "risk-matrix.svg")
