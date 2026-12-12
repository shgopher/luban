#!/usr/bin/env python3
"""生成第 43 章概论的章节依赖图；无第三方依赖。"""
from pathlib import Path

OUT = Path(__file__).with_name("chapter-map.svg")

W, H = 1040, 820
INK = "#172033"
MUTED = "#667085"
TEAL = "#0f766e"
TEAL_BG = "#e8f3f1"
AMBER = "#b45309"
AMBER_BG = "#fbf1e4"
BLUE = "#1d4ed8"
BLUE_BG = "#eef2ff"
GRAY_BG = "#fff"
BORDER = "#dedbd2"

parts = [
    f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" '
    'font-family="-apple-system, \'PingFang SC\', \'Hiragino Sans GB\', \'Microsoft YaHei\', sans-serif">',
    f'<rect width="{W}" height="{H}" fill="#fcfbf8"/>',
    '<text x="40" y="50" font-size="27" font-weight="700" fill="#172033">第 43 章：把一条事实交给别人，要付哪些账</text>',
    '<text x="40" y="80" font-size="14" fill="#667085">先定谁收与允许多坏，再定顺序与读法；然后算账、加时间、选底座、兜规模</text>',
]

def box(x, y, w, h, no, title, question, delivery, color, bg):
    parts.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{bg}" stroke="{color}" stroke-width="1.6"/>')
    parts.append(f'<text x="{x+18}" y="{y+30}" font-size="16.5" font-weight="700" fill="{color}">{no}  {title}</text>')
    parts.append(f'<text x="{x+18}" y="{y+57}" font-size="14" fill="{INK}">{question}</text>')
    parts.append(f'<text x="{x+18}" y="{y+82}" font-size="12.5" fill="{MUTED}">{delivery}</text>')

def arrow(x, y1, y2, color):
    parts.append(f'<line x1="{x}" y1="{y1}" x2="{x}" y2="{y2}" stroke="{color}" stroke-width="2"/>')
    parts.append(f'<path d="M{x-6} {y2-6} L{x} {y2} L{x+6} {y2-6}" fill="none" stroke="{color}" stroke-width="2"/>')

def label(y, text, color):
    parts.append(f'<text x="16" y="{y}" font-size="13" font-weight="700" fill="{color}">{text}</text>')

# 第一层：选择
label(164, "选", TEAL)
box(60, 110, 450, 100, "43.1", "消息模型：谁收？", "一条只给一个人，还是人人各一份？", "交付：点对点 / 发布订阅与成本", TEAL, TEAL_BG)
box(530, 110, 450, 100, "43.2", "投递语义：允许多坏？", "会丢、会重，还是端到端恰好一次？", "交付：生产 / 存储 / 消费三段判据", TEAL, TEAL_BG)
arrow(285, 210, 246, TEAL)
arrow(755, 210, 246, TEAL)

# 第二层：秩序
label(302, "定", TEAL)
box(60, 248, 450, 100, "43.3", "顺序与分区：怎么排队？", "同一订单的先后，靠什么 key 换？", "交付：分区内有序、倾斜与扩容代价", TEAL, TEAL_BG)
box(530, 248, 450, 100, "43.4", "消费组：谁来读？", "成员一变，为什么要重新分工？", "交付：租约、再均衡与重放边界", TEAL, TEAL_BG)
arrow(285, 348, 384, TEAL)
arrow(755, 348, 384, TEAL)

# 第三层：账
label(440, "账", AMBER)
box(60, 386, 450, 100, "43.5", "积压与背压：账是真的吗？", "先算 C − P，再问分区够不够", "交付：LAG 真假、有界在途、停拉 / 预取", AMBER, AMBER_BG)
box(530, 386, 450, 100, "43.6", "可靠投递：崩了怎么办？", "先提交还是先处理，重复谁吃掉？", "交付：位点时机、去重位、死信", AMBER, AMBER_BG)
arrow(285, 486, 520, AMBER)
arrow(755, 486, 520, AMBER)

# 第四层：时间与底座
label(584, "兜", BLUE)
small = [
    ("43.7", "延迟消息", "到期前存哪", "到点谁叫醒"),
    ("43.8", "产品对比", "模型不是跑分", "Kafka / MQ / NATS"),
    ("43.9", "存储与索引", "只追加 + 索引", "回放的前提"),
    ("43.10", "复制与高可用", "写几副本回执", "ISR 与丢数据"),
    ("43.11", "MQTT 与连接", "设备协议很小", "重连风暴很凶"),
]
for i, (no, title, q, d) in enumerate(small):
    x = 60 + i * 192
    parts.append(f'<rect x="{x}" y="524" width="152" height="122" rx="10" fill="{BLUE_BG}" stroke="{BLUE}" stroke-width="1.6"/>')
    parts.append(f'<text x="{x+12}" y="552" font-size="14.5" font-weight="700" fill="{BLUE}">{no}</text>')
    parts.append(f'<text x="{x+12}" y="578" font-size="14" font-weight="700" fill="{INK}">{title}</text>')
    parts.append(f'<text x="{x+12}" y="604" font-size="12.5" fill="{INK}">{q}</text>')
    parts.append(f'<text x="{x+12}" y="628" font-size="12" fill="{MUTED}">{d}</text>')

parts.append('<rect x="60" y="690" width="920" height="86" rx="10" fill="#ffffff" stroke="' + BORDER + '" stroke-width="1.6"/>')
parts.append('<text x="80" y="720" font-size="16.5" font-weight="700" fill="#172033">一句话读法</text>')
parts.append('<text x="80" y="746" font-size="14" fill="#172033">先选语义，再谈吞吐；LAG 是账不是速度；能回放的前提是消息还在，而「还在」由存储与复制兑现。</text>')
parts.append('<text x="80" y="768" font-size="12.5" fill="#667085">横切：设备场景走 43.11，其余服务间消息按 43.1 → 43.6 的主线读；选型时才进 43.8 → 43.10。</text>')
parts.append('</svg>')

OUT.write_text("\n".join(parts) + "\n", encoding="utf-8")
print(OUT)
