#!/usr/bin/env python3
"""生成第 47 章概论的地图（无第三方依赖）。

用法：python3 assets/47.0/make-figures.py
输出：assets/47.0/chapter-map.svg

图里的节号、问题、交付物都来自 v2/L4-组件与技术/47-网关与入口/0-概论.md。
这是一张静态结构图（四步主链 + 三个长期问题 + 一条横切），不做动画。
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


def box(x, y, w, h, index, section, question, deliverable, accent=TEAL, fill=TEAL_BG):
    label = f"{index}  {section}" if index else section
    return (f'  <rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{fill}" stroke="{accent}" stroke-width="1.6"/>\n'
            f'  <text x="{x + 18}" y="{y + 30}" font-size="16.5" font-weight="700" fill="{accent}">{label}</text>\n'
            f'  <text x="{x + 18}" y="{y + 54}" font-size="14" fill="{INK}">{question}</text>\n'
            f'  <text x="{x + 18}" y="{y + 76}" font-size="12.5" fill="{MUTED}">{deliverable}</text>\n')


def arrow(x1, y1, x2, y2, color=TEAL, dash=False):
    d = ' stroke-dasharray="6 5"' if dash else ""
    return (f'  <line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" stroke-width="2"{d}/>\n'
            f'  <path d="M{x2 - 6} {y2 - 6} L{x2} {y2} L{x2 - 6} {y2 + 6}" fill="none" stroke="{color}" stroke-width="2"/>\n')


def main():
    w, h = 1020, 700
    svg = [head(w, h,
                "第 47 章：入口只做粗治理",
                "同一批请求，四层只看得见四段事实；把细判断留在服务，不是偏心，是那儿才有数据")]

    # 左列：一条请求怎么进来
    lx, lw, lh = 50, 470, 84
    left = [
        ("①", "接通 · 47.1 反向代理", "谁替后端接连接、终结 TLS？", "交付：超时阶梯 + 连接池 + 缓冲"),
        ("②", "治理 · 47.2 API 网关", "每个 API 都要的那套规则放哪？", "交付：认证、配额键、版本"),
        ("③", "切流 · 47.3 路由与灰度", "按哪个键切、怎么不来回跳？", "交付：分流键 + 粘性 + 指标"),
        ("④", "判定 · 47.4 鉴权与限流分层", "这个判断，哪一层有数据？", "交付：认证在边界、授权在服务"),
    ]
    lys = [104, 216, 328, 440]
    for (idx, sec, q, d), y in zip(left, lys):
        svg.append(box(lx, y, lw, lh, idx, sec, q, d))
    for i in range(3):
        svg.append(arrow(lx + lw // 2, lys[i] + lh + 2, lx + lw // 2, lys[i + 1] - 4))
    for y, note in ((lys[0] + lh - 6, "先有连接，才谈治理"),
                    (lys[1] + lh - 6, "有了治理，才敢按版本放量"),
                    (lys[2] + lh - 6, "放量会踩到越权，才要定归属")):
        svg.append(f'  <text x="{lx + lw - 14}" y="{y}" font-size="12" fill="{MUTED}" text-anchor="end">{note}</text>')

    # 右列：这套东西长期怎么不出事
    rx, rw, rh = 596, 374, 84
    right = [
        ("⑤", "边界 · 47.5 南北向与东西向", "内网要不要也加密、也重试？", "交付：收口 + mTLS + 单层重试"),
        ("⑥", "契约 · 47.6 API 设计规范", "什么改动算把调用方弄坏？", "交付：机器能判的破坏性变更"),
        ("⑦", "生态 · 47.7 开放平台", "别人凭什么替你做事、怎么计费？", "交付：授权 / 推送 / 计量口径"),
    ]
    rys = [130, 242, 354]
    svg.append(f'  <text x="{rx}" y="100" font-size="14" font-weight="700" fill="{WARN}">④ 之后的三件事：不是下一步，是三个长期问题</text>')
    for (idx, sec, q, d), y in zip(right, rys):
        svg.append(box(rx, y, rw, rh, idx, sec, q, d, accent=WARN, fill=WARN_BG))
    # ④ → 右列的虚线总线
    bus = 556
    svg.append(f'  <line x1="{lx + lw}" y1="{lys[3] + lh // 2}" x2="{bus}" y2="{lys[3] + lh // 2}" stroke="{WARN}" stroke-width="2" stroke-dasharray="6 5"/>')
    svg.append(f'  <line x1="{bus}" y1="{lys[3] + lh // 2}" x2="{bus}" y2="{rys[0] + rh // 2}" stroke="{WARN}" stroke-width="2" stroke-dasharray="6 5"/>')
    for y in rys:
        svg.append(arrow(bus, y + rh // 2, rx - 6, y + rh // 2, color=WARN, dash=True))

    # 底部横切：容量与控制面
    by, bh = 552, 84
    svg.append(f'  <rect x="50" y="{by}" width="900" height="{bh}" rx="10" fill="#fff" stroke="{GRID}" stroke-width="1.6"/>')
    svg.append(f'  <text x="70" y="{by + 30}" font-size="16.5" font-weight="700" fill="{INK}">⑧ 横切全部 · 47.8 容量与控制面</text>')
    svg.append(f'  <text x="70" y="{by + 54}" font-size="14" fill="{INK}">能扩到多少、配置怎么可靠地送到每个实例？</text>')
    svg.append(f'  <text x="70" y="{by + 76}" font-size="12.5" fill="{MUTED}">交付：两段式容量（先算核数、再用单机上限否决）+ xDS 灰度发布与回滚</text>')
    svg.append(f'  <text x="930" y="{by + 76}" font-size="12.5" fill="{MUTED}" text-anchor="end">上面七节都要落到这一层</text>')

    # 结论带
    svg.append(f'  <text x="50" y="{h - 28}" font-size="13.5" font-weight="700" fill="{TEAL}">一句话读法：能在这层判的，前提是这层有数据；要业务数据的判断，留给服务——这不是分工偏好，是数据在哪。</text>')
    svg.append("</svg>\n")

    out = Path(__file__).resolve().parent
    (out / "chapter-map.svg").write_text("".join(svg), encoding="utf-8")
    print("wrote", out / "chapter-map.svg")


if __name__ == "__main__":
    main()
