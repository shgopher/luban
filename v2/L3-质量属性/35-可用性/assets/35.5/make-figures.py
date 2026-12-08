#!/usr/bin/env python3
"""生成 35.5 的两张静态图（无第三方依赖，数字全部来自真实输出）。

用法：
    cd tools/examples/35.5-retry-budget && go run . -csv > buckets.csv
    python3 v2/L3-质量属性/35-可用性/assets/35.5/make-figures.py

输入：tools/examples/35.5-retry-budget/buckets.csv（三种退避的 100ms 分桶计数）
输出：assets/35.5/timeout-budget.svg、assets/35.5/retry-storm.svg

图一的预算链数字来自正文「超时不是一个数，是一条预算」那张表的同一组口径：
网关 1000 / A 900 / B 600 / C 300，每跳自留 10%–20%。
图二的峰值 1000 / 1000 / 164 与末次重试 4.0s / 15.0s / 14.1s 来自 `go run .` 的第 ② 段。
"""
import csv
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
REPO = HERE.parents[4]
BUCKETS = REPO / "tools/examples/35.5-retry-budget/buckets.csv"


def head(w, h, title, subtitle):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="{FONT}">
  <rect width="{w}" height="{h}" fill="{BG}"/>
  <text x="40" y="52" font-size="26" font-weight="700" fill="{INK}">{title}</text>
  <text x="40" y="82" font-size="14" fill="{MUTED}">{subtitle}</text>
'''


# ---------------- 图一：剩余预算沿链路收缩 ----------------

def timeout_budget():
    w, h = 1000, 500
    x0, x1 = 130, 930
    scale = (x1 - x0) / 1000.0

    def X(ms):
        return x0 + ms * scale

    s = [head(w, h,
              "剩余预算沿链路一层层缩：每跳都先扣掉自己的开销",
              "每跳至少留 10%，内层按排队时间放宽；深色 = 给下游，浅色 = 自己花的")]
    for ms in range(0, 1001, 250):
        s.append(f'  <line x1="{X(ms):.1f}" y1="118" x2="{X(ms):.1f}" y2="430" stroke="{GRID}" stroke-width="1"/>')
        s.append(f'  <text x="{X(ms):.1f}" y="108" font-size="12" fill="{MUTED}" text-anchor="middle">{ms}ms</text>')

    rows = [
        ("网关", 1000, 900, "自己留 100ms：解析、鉴权 50 + 余量 50", TEAL),
        ("服务 A", 900, 600, "自己留 300ms：序列化、日志 100 + 排队余量 200", BLUE),
        ("服务 B", 600, 300, "自己留 300ms：连接、编码 100 + 排队余量 200", AMBER),
        ("服务 C", 300, 0, "300ms 全在这跳：开销 100 + 余量 200，没有下一跳", DANGER),
    ]
    y = 150
    for name, budget, downstream, note, color in rows:
        s.append(f'  <text x="40" y="{y + 26}" font-size="16" font-weight="600" fill="{INK}">{name}</text>')
        s.append(f'  <rect x="{X(0):.1f}" y="{y}" width="{X(budget) - X(0):.1f}" height="32" fill="{color}" rx="3"/>')
        if downstream > 0:
            s.append(f'  <rect x="{X(downstream):.1f}" y="{y}" width="{X(budget) - X(downstream):.1f}" height="32" fill="#ffffff" opacity="0.6" rx="3"/>')
            # 深色部分 = 给下游的预算；浅色部分 = 本跳自己的开销
            s.append(f'  <text x="{X(downstream) - 8:.1f}" y="{y + 22}" font-size="13" fill="#ffffff" text-anchor="end">给下游 {downstream}ms</text>')
            s.append(f'  <text x="{X(budget) - 6:.1f}" y="{y + 52}" font-size="12" fill="{MUTED}" text-anchor="end">{budget - downstream}ms</text>')
        else:
            s.append(f'  <rect x="{X(0):.1f}" y="{y}" width="{X(budget) - X(0):.1f}" height="32" fill="#ffffff" opacity="0.6" rx="3"/>')
            s.append(f'  <text x="{(X(budget) + X(0)) / 2:.1f}" y="{y + 22}" font-size="13" fill="{INK}" text-anchor="middle">全部 300ms 用在这跳</text>')
        s.append(f'  <text x="{x0}" y="{y + 52}" font-size="12" fill="{MUTED}">{name}：{note}</text>')
        y += 74
    s.append(f'  <text x="40" y="{y + 22}" font-size="13" fill="{MUTED}">读法：服务 C 的 300ms 不是拍脑袋定的，是 A、B 各自扣完成本后剩下的。若 C 自己配 800ms，那 500ms 里 C 即使成功，上游也早就返回了。</text>')
    s.append("</svg>\n")
    return "".join(s)


# ---------------- 图二：三种退避的重试峰值，数字来自 buckets.csv ----------------

def retry_storm():
    rows = {}
    with BUCKETS.open(encoding="utf-8") as f:
        for r in csv.DictReader(f):
            rows.setdefault(r["strategy"], []).append((int(r["bucket_ms"]), int(r["count"])))

    w, h = 1000, 560
    left, right = 190, 950
    span = 16000.0
    scale = (right - left) / span
    top, row_h = 135, 120

    def X(ms):
        return left + ms * scale

    s = [head(w, h,
              "同一刻失败：固定与指数峰值一样是 1000，抖动把它压到 164",
              "1000 个客户端、各重试 4 次、每 100ms 一桶；纵轴是这一桶里挤了多少次重试")]
    for ms in range(0, 16001, 2000):
        s.append(f'  <line x1="{X(ms):.1f}" y1="{top - 10}" x2="{X(ms):.1f}" y2="{top + 3 * row_h + 10}" stroke="{GRID}" stroke-width="1"/>')
        s.append(f'  <text x="{X(ms):.1f}" y="{top + 3 * row_h + 32}" font-size="12" fill="{MUTED}" text-anchor="middle">{ms // 1000}s</text>')

    meta = [
        ("固定 1s", "峰值 1000 次/100ms，末次重试 4.0s", DANGER, 1000),
        ("指数退避", "峰值 1000 次/100ms，末次重试 15.0s", AMBER, 1000),
        ("指数+full jitter", "峰值 164 次/100ms，末次重试 14.1s", TEAL, 164),
    ]
    for i, (name, note, color, peak) in enumerate(meta):
        y = top + i * row_h
        s.append(f'  <text x="40" y="{y + 34}" font-size="16" font-weight="600" fill="{INK}">{name}</text>')
        s.append(f'  <text x="40" y="{y + 56}" font-size="12" fill="{MUTED}">{note}</text>')
        s.append(f'  <line x1="{left}" y1="{y + 80}" x2="{right}" y2="{y + 80}" stroke="{GRID}" stroke-width="1"/>')
        for ms, count in sorted(rows.get(name, [])):
            if count <= 0:
                continue
            bh = count / 1000.0 * 72
            s.append(f'  <rect x="{X(ms):.1f}" y="{y + 80 - bh:.1f}" width="2.4" height="{bh:.1f}" fill="{color}" opacity="0.85"/>')
        # 峰值标注
        s.append(f'  <text x="{right}" y="{y + 24}" font-size="13" fill="{color}" text-anchor="end">{peak} 次/100ms</text>')

    s.append(f'  <text x="40" y="{top + 3 * row_h + 60}" font-size="13" fill="{MUTED}">固定与指数：每次重试都落在同一毫秒，只是时间点从 1/2/3/4s 换成 1/3/7/15s。抖动：把同一毫秒的 1000 个请求摊到整个等待区间，峰值降到约 1/6。</text>')
    s.append("</svg>\n")
    return "".join(s)


if __name__ == "__main__":
    (HERE / "timeout-budget.svg").write_text(timeout_budget(), encoding="utf-8")
    (HERE / "retry-storm.svg").write_text(retry_storm(), encoding="utf-8")
    print("wrote", HERE / "timeout-budget.svg")
    print("wrote", HERE / "retry-storm.svg")
