#!/usr/bin/env python3
"""生成 35.8 的两张静态图（无第三方依赖，数字全部来自示例区真实输出）。

用法：
    cd tools/examples/35.8-isolation && go run . -demo=pool
    python3 v2/L3-质量属性/35-可用性/assets/35.8/make-figures.py

输出：assets/35.8/isolation-levels.svg、assets/35.8/shared-pool-timeline.svg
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
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


# ---------------- 图一：四层盒子 ----------------

def isolation_levels():
    w, h = 1000, 580
    s = [head(w, h,
              "四层盒子：每升一层，切断一种共享资源，也多付一份碎片",
              "影响面按各自的典型场景估（10 个接口 / 10 个副本 / 4 个单元），碎片是量级；口径见正文")]
    s.append(f'  <text x="40" y="120" font-size="12" fill="{MUTED}">层级</text>')
    s.append(f'  <text x="250" y="120" font-size="12" fill="{MUTED}">切断的共享资源</text>')
    s.append(f'  <text x="640" y="120" font-size="12" fill="{MUTED}">一个故障的影响面</text>')
    s.append(f'  <text x="880" y="120" font-size="12" fill="{MUTED}">容量碎片</text>')

    rows = [
        ("线程 / 协程池", "同一进程的线程池、队列", 10, "10%", "10–20%", BLUE,
         "按依赖分池：一个下游慢，只吃自己那格"),
        ("进程 / 容器", "堆、GC、崩溃、文件描述符", 10, "10%", "30–50%", TEAL,
         "一个容器 OOM 或 panic，邻居不受影响"),
        ("资源配额", "CPU、内存、IO 的无限抢占", 0, "只防“吃太多”", "超卖 1.5–3×", AMBER,
         "cgroup / 池上限：约束用量，不隔离“变慢”"),
        ("集群 / 单元", "控制面、机房、电源、光缆", 25, "25%", "33%+", DANGER,
         "一个单元挂，只有这一格用户受影响"),
    ]
    y = 150
    for name, cut, pct, label, frag, color, note in rows:
        s.append(f'  <rect x="40" y="{y}" width="920" height="82" rx="10" fill="{color}" opacity="0.05"/>')
        s.append(f'  <rect x="40" y="{y}" width="6" height="82" rx="3" fill="{color}"/>')
        s.append(f'  <text x="64" y="{y + 30}" font-size="17" font-weight="700" fill="{INK}">{name}</text>')
        s.append(f'  <text x="64" y="{y + 55}" font-size="12" fill="{MUTED}">{note}</text>')
        s.append(f'  <text x="250" y="{y + 38}" font-size="13" fill="{INK}">{cut}</text>')
        if pct:
            bw = 220 * pct / 100.0
            s.append(f'  <rect x="640" y="{y + 22}" width="220" height="22" rx="4" fill="{GRID}"/>')
            s.append(f'  <rect x="640" y="{y + 22}" width="{bw:.1f}" height="22" rx="4" fill="{color}"/>')
            s.append(f'  <text x="{640 + bw + 8:.1f}" y="{y + 38}" font-size="12" fill="{MUTED}">{label}</text>')
        else:
            s.append(f'  <rect x="640" y="{y + 22}" width="220" height="22" rx="4" fill="none" stroke="{GRID}" stroke-dasharray="5 4"/>')
            s.append(f'  <text x="650" y="{y + 38}" font-size="12" fill="{AMBER}">只防“吃太多”，防不了“变慢”</text>')
        s.append(f'  <text x="880" y="{y + 38}" font-size="13" font-weight="600" fill="{color}">{frag}</text>')
        y += 96

    s.append(f'  <text x="40" y="{y + 18}" font-size="13" fill="{MUTED}">读法：强度每升一级，影响面小一截，但每层都要各留一份余量，跨层调用也从纳秒变成毫秒。多数服务停在第一、三层，只有 P0 链路上第二、四层。</text>')
    s.append("</svg>\n")
    return "".join(s)


# ---------------- 图二：共享池的 6 秒 ----------------

def shared_pool_timeline():
    w, h = 1000, 520
    left, right = 150, 940
    span = 6000.0
    scale = (right - left) / span

    def X(ms):
        return left + ms * scale

    s = [head(w, h,
              "只占 10% 流量的下游，在共享池里杀掉三分之二的健康请求",
              "2000 QPS / 200 线程；第 0 个下游 2s–5s RT 10ms→3s；成功 P99 371ms、完成 P99 2054ms；来自 go run . -demo=pool")]

    # 故障窗口底色
    s.append(f'  <rect x="{X(2000):.1f}" y="120" width="{X(5000) - X(2000):.1f}" height="300" fill="{DANGER}" opacity="0.06"/>')
    for ms in [0, 1000, 2000, 3000, 4000, 5000, 6000]:
        s.append(f'  <line x1="{X(ms):.1f}" y1="112" x2="{X(ms):.1f}" y2="430" stroke="{GRID}" stroke-width="1"/>')
        s.append(f'  <text x="{X(ms):.1f}" y="450" font-size="12" fill="{MUTED}" text-anchor="middle">{ms // 1000}s</text>')
    s.append(f'  <line x1="{X(2000):.1f}" y1="112" x2="{X(2000):.1f}" y2="430" stroke="{DANGER}" stroke-width="1.5" stroke-dasharray="5 4"/>')
    s.append(f'  <text x="{X(2000) + 6:.1f}" y="104" font-size="12" fill="{DANGER}">2s 故障注入</text>')
    s.append(f'  <line x1="{X(5000):.1f}" y1="112" x2="{X(5000):.1f}" y2="430" stroke="{TEAL}" stroke-width="1.5" stroke-dasharray="5 4"/>')
    s.append(f'  <text x="{X(5000) + 6:.1f}" y="104" font-size="12" fill="{TEAL}">5s 恢复</text>')
    s.append(f'  <line x1="{X(3000):.1f}" y1="160" x2="{X(3000):.1f}" y2="380" stroke="{AMBER}" stroke-width="1.5" stroke-dasharray="3 4"/>')
    s.append(f'  <text x="{X(3000) - 4:.1f}" y="152" font-size="12" fill="{AMBER}" text-anchor="end">3s 池满：200 个线程全被故障请求占住</text>')

    rows = [
        ("故障下游 RT", [(0, 2000, "10ms", TEAL), (2000, 5000, "3000ms", DANGER), (5000, 6000, "10ms", TEAL)], 170),
        ("健康完成P99", [(0, 2000, "10ms", TEAL), (2000, 5000, "2054ms", DANGER), (5000, 6000, "10ms", TEAL)], 260),
        ("健康接口成功率", [(0, 2000, "100%", TEAL), (2000, 5000, "33.2%", DANGER), (5000, 6000, "100%", TEAL)], 350),
    ]
    for name, blocks, y in rows:
        s.append(f'  <text x="40" y="{y + 20}" font-size="14" font-weight="600" fill="{INK}">{name}</text>')
        for start, end, label, color in blocks:
            x0, x1 = X(start), X(end)
            s.append(f'  <rect x="{x0 + 2:.1f}" y="{y}" width="{x1 - x0 - 4:.1f}" height="32" rx="4" fill="{color}" opacity="0.14"/>')
            s.append(f'  <rect x="{x0 + 2:.1f}" y="{y}" width="{x1 - x0 - 4:.1f}" height="32" rx="4" fill="none" stroke="{color}" stroke-width="1.2"/>')
            s.append(f'  <text x="{(x0 + x1) / 2:.1f}" y="{y + 21}" font-size="13" font-weight="600" fill="{color}" text-anchor="middle">{label}</text>')

    s.append(f'  <text x="40" y="{475}" font-size="13" fill="{MUTED}">共享池：整个 6 秒 3699 个健康请求被挤掉（故障 3 秒窗口 3609 个）；换成 10 个 20 线程池，健康接口 0 次超时、0 次拒绝。</text>')
    s.append("</svg>\n")
    return "".join(s)


if __name__ == "__main__":
    (HERE / "isolation-levels.svg").write_text(isolation_levels(), encoding="utf-8")
    (HERE / "shared-pool-timeline.svg").write_text(shared_pool_timeline(), encoding="utf-8")
    print("wrote isolation-levels.svg, shared-pool-timeline.svg")
