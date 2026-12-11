#!/usr/bin/env python3
"""生成 45.2 的两张静态 SVG。数据全部来自 code/main.go 的真实输出，不手填。

用法：python3 mkfig.py   （在 assets/45.2/ 目录下跑）
"""
import math
from pathlib import Path

HERE = Path(__file__).parent

# ---- 图 1：词频饱和 ----
# 数据源：code/main.go「== 5. k1 控制…」与 TF-IDF 的线性项
TFS = [1, 2, 3, 5, 10, 20, 50]
K1 = {0.6: [0.6250, 0.7692, 0.8333, 0.8929, 0.9434, 0.9709, 0.9881],
      1.2: [0.4545, 0.6250, 0.7143, 0.8065, 0.8929, 0.9434, 0.9766],
      2.0: [0.3333, 0.5000, 0.6000, 0.7143, 0.8333, 0.9091, 0.9615]}
COLORS = {0.6: "#16a34a", 1.2: "#1d4ed8", 2.0: "#c2410c"}


def fig_saturation():
    W, H = 1220, 700
    px, py, pw, ph = 110, 150, 1000, 420
    xmax, ymax = 50.0, 1.0

    def X(v):
        return px + pw * (v / xmax) ** 0.6   # 用幂轴让前几个点不挤在一起

    def Y(v):
        return py + ph - ph * (v / ymax)

    out = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" '
           f'font-family="-apple-system, \'PingFang SC\', \'Hiragino Sans GB\', \'Microsoft YaHei\', sans-serif">',
           f'<rect width="{W}" height="{H}" fill="#fcfbf8"/>',
           '<text x="40" y="52" font-size="26" font-weight="700" fill="#172033">'
           '同一个词出现 50 次，TF-IDF 还在涨，BM25 早就停了</text>',
           '<text x="40" y="82" font-size="14" fill="#667085">'
           '纵轴是「词频项」对总分的贡献（0~1）；横轴是这个词在文档里出现的次数。'
           '数值来自示例程序 == 5 == 的真实输出</text>',
           '<text x="40" y="104" font-size="14" fill="#667085">'
           'k1 越小饱和越早（更早认定“够了”），k1 越大越接近线性。默认 k1=1.2</text>']

    # 网格与坐标轴
    for i in range(6):
        v = i * 0.2
        y = Y(v)
        out.append(f'<line x1="{px}" y1="{y:.1f}" x2="{px+pw}" y2="{y:.1f}" stroke="#e4e7ec" stroke-width="1"/>')
        out.append(f'<text x="{px-14}" y="{y+5:.1f}" font-size="13" fill="#667085" text-anchor="end">{v:.1f}</text>')
    for v in TFS:
        x = X(v)
        out.append(f'<line x1="{x:.1f}" y1="{py}" x2="{x:.1f}" y2="{py+ph}" stroke="#f2f4f7" stroke-width="1"/>')
        out.append(f'<text x="{x:.1f}" y="{py+ph+26}" font-size="13" fill="#667085" text-anchor="middle">{v}</text>')
    out.append(f'<line x1="{px}" y1="{py+ph}" x2="{px+pw}" y2="{py+ph}" stroke="#98a2b3" stroke-width="2"/>')
    out.append(f'<line x1="{px}" y1="{py}" x2="{px}" y2="{py+ph}" stroke="#98a2b3" stroke-width="2"/>')
    out.append(f'<text x="{px+pw/2:.0f}" y="{py+ph+58}" font-size="15" fill="#172033" text-anchor="middle">'
               f'这个词在文档里出现的次数（tf）</text>')
    out.append(f'<text x="34" y="{py+ph/2:.0f}" font-size="15" fill="#172033" text-anchor="middle" '
               f'transform="rotate(-90 34 {py+ph/2:.0f})">词频项对总分的贡献</text>')

    # TF-IDF 的线性项（按 tf/50 归一，仅用于展示“它不封顶”）
    pts = " ".join(f"{X(v):.1f},{Y(v/50):.1f}" for v in TFS)
    out.append(f'<polyline points="{pts}" fill="none" stroke="#98a2b3" stroke-width="3" stroke-dasharray="8 6"/>')

    for k, vals in K1.items():
        pts = " ".join(f"{X(t):.1f},{Y(v):.1f}" for t, v in zip(TFS, vals))
        out.append(f'<polyline points="{pts}" fill="none" stroke="{COLORS[k]}" stroke-width="3"/>')
        for t, v in zip(TFS, vals):
            out.append(f'<circle cx="{X(t):.1f}" cy="{Y(v):.1f}" r="4.5" fill="{COLORS[k]}"/>')

    # 图例放进右下角的空白区（三条曲线在 tf 大的一端挤在一起，标在曲线上必然重叠）
    lx, ly = px + pw - 430, py + ph - 190
    out.append(f'<rect x="{lx}" y="{ly}" width="410" height="170" rx="8" fill="#ffffff" stroke="#d0d5dd"/>')
    out.append(f'<text x="{lx+18}" y="{ly+30}" font-size="14" font-weight="700" fill="#172033">图例</text>')
    rows = [("k1=0.6", COLORS[0.6], False, "饱和最早：出现 3 次就基本到顶"),
            ("k1=1.2", COLORS[1.2], False, "默认：出现 10 次后增长很慢"),
            ("k1=2.0", COLORS[2.0], False, "最接近线性：堆砌仍有收益"),
            ("TF-IDF", "#98a2b3", True, "线性、不封顶（图中按 tf/50 归一）")]
    for i, (name, color, dashed, note) in enumerate(rows):
        yy = ly + 58 + i * 28
        dash = ' stroke-dasharray="8 6"' if dashed else ""
        out.append(f'<line x1="{lx+18}" y1="{yy-5}" x2="{lx+58}" y2="{yy-5}" stroke="{color}" '
                   f'stroke-width="3"{dash}/>')
        out.append(f'<text x="{lx+68}" y="{yy}" font-size="13" font-weight="700" fill="{color}">{name}</text>')
        out.append(f'<text x="{lx+148}" y="{yy}" font-size="12.5" fill="#667085">{note}</text>')

    # 关键读数标注
    out.append(f'<line x1="{X(10):.1f}" y1="{Y(0.8929):.1f}" x2="{X(10):.1f}" y2="{Y(0.4545):.1f}" '
               f'stroke="#1d4ed8" stroke-width="1.5" stroke-dasharray="4 4"/>')
    out.append(f'<text x="{X(10)+12:.1f}" y="{Y(0.67):.1f}" font-size="13" fill="#1d4ed8">'
               f'tf=10 时 k1=1.2 已到 0.89，tf=1 才 0.45：多出现 9 次只多拿 0.44</text>')

    out.append(f'<rect x="40" y="{H-96}" width="{W-80}" height="70" rx="8" fill="#f8fafc" stroke="#d0d5dd"/>')
    out.append(f'<text x="60" y="{H-66}" font-size="14" font-weight="700" fill="#172033">读图只记一句</text>')
    out.append(f'<text x="60" y="{H-42}" font-size="14" fill="#667085">'
               f'BM25 的词频项有一条天花板：文档把关键词堆 100 遍，也拿不到比堆 20 遍多多少分。'
               f'这就是「关键词堆砌」在 BM25 下不再划算的原因。</text>')
    out.append("</svg>")
    (HERE / "bm25-saturation.svg").write_text("\n".join(out), encoding="utf-8")


# ---- 图 2：长度惩罚 + 业务权重淹没相关性 ----
# 数据源：code/main.go「== 6. b 控制…」与「== 8. 业务权重」
B_VALS = [(0.00, 0.5845), (0.30, 0.4885), (0.75, 0.3920), (1.00, 0.3533)]
# doc, 标题, 纯 BM25 分, BM25×log1p(销量) 分, 人工标注
BIZ = [(12, "手机屏幕上门维修", 0.5845, 0.000, 3),
       (0, "手机屏幕更换教程", 0.6366, 3.053, 3),
       (9, "手机屏幕碎了怎么办", 0.5845, 3.252, 3),
       (5, "手机屏幕总成 原装拆机件", 0.5403, 3.151, 3),
       (2, "手机屏幕保护膜", 0.6988, 6.422, 2),
       (8, "屏幕清洁剂 手机适用", 0.6366, 3.861, 1),
       (1, "手机维修 屏幕维修 电池…", 0.3920, 1.087, 0),
       (6, "手机壳 手机膜 手机支架 套装", 0.2431, 1.860, 0)]


def fig_biz():
    W, H = 1220, 860
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" '
           f'font-family="-apple-system, \'PingFang SC\', \'Hiragino Sans GB\', \'Microsoft YaHei\', sans-serif">',
           f'<rect width="{W}" height="{H}" fill="#fcfbf8"/>',
           '<text x="40" y="52" font-size="26" font-weight="700" fill="#172033">'
           '销量一乘进来，最相关的商品掉到最后一名</text>',
           '<text x="40" y="82" font-size="14" fill="#667085">'
           '左：b 参数怎么惩罚长文档。右：同一条查询，BM25 × log1p(销量) 之后的名次变化。'
           '数据来自示例程序 == 6 == 与 == 8 ==</text>',
           '<text x="40" y="104" font-size="14" fill="#667085">'
           '「标注」是人工给的相关性（0 不相关 … 3 最相关），只用来算 NDCG，不参与打分</text>']

    # --- 左：b 参数 ---
    out.append('<text x="40" y="158" font-size="18" font-weight="700" fill="#172033">'
               '① b 越大，长文档被扣得越狠</text>')
    out.append('<text x="40" y="182" font-size="13" fill="#667085">'
               'doc1「手机维修 屏幕维修 电池维修 主板维修 摄像头维修」，标题 11 个 term</text>')
    bx, by, bw, bh = 90, 215, 420, 300
    bmax = 0.65
    for i in range(5):
        v = i * 0.15
        y = by + bh - bh * (v / bmax)
        out.append(f'<line x1="{bx}" y1="{y:.1f}" x2="{bx+bw}" y2="{y:.1f}" stroke="#e4e7ec"/>')
        out.append(f'<text x="{bx-12}" y="{y+5:.1f}" font-size="12" fill="#667085" text-anchor="end">{v:.2f}</text>')
    out.append(f'<line x1="{bx}" y1="{by+bh}" x2="{bx+bw}" y2="{by+bh}" stroke="#98a2b3" stroke-width="2"/>')
    barw = 62
    for i, (bb, score) in enumerate(B_VALS):
        x = bx + 30 + i * 95
        h = bh * (score / bmax)
        color = "#1d4ed8" if abs(bb - 0.75) < 1e-9 else "#93c5fd"
        out.append(f'<rect x="{x}" y="{by+bh-h:.1f}" width="{barw}" height="{h:.1f}" rx="4" fill="{color}"/>')
        out.append(f'<text x="{x+barw/2:.1f}" y="{by+bh-h-10:.1f}" font-size="13" font-weight="700" '
                   f'fill="#172033" text-anchor="middle">{score:.4f}</text>')
        out.append(f'<text x="{x+barw/2:.1f}" y="{by+bh+24}" font-size="13" fill="#667085" '
                   f'text-anchor="middle">b={bb:.2f}</text>')
    out.append(f'<text x="{bx+bw/2:.0f}" y="{by+bh+52}" font-size="13" fill="#172033" text-anchor="middle">'
               f'b=0 不惩罚长度 → b=1 完全按长度归一；默认 0.75</text>')
    out.append(f'<text x="{bx+bw/2:.0f}" y="{by+bh+76}" font-size="13" fill="#667085" text-anchor="middle">'
               f'同一篇长文档，b 从 0 到 1 得分降了 {(1-0.3533/0.5845)*100:.0f}%</text>')

    # --- 右：名次变化 ---
    out.append('<text x="600" y="158" font-size="18" font-weight="700" fill="#172033">'
               '② 业务权重把相关性淹没</text>')
    out.append('<text x="600" y="182" font-size="13" fill="#667085">'
               '左列是纯 BM25 的得分，右列是乘上 log1p(销量) 之后的得分；条越长分越高</text>')
    rx, ry = 600, 215
    rowh = 56
    out.append(f'<text x="{rx+250}" y="{ry}" font-size="13" font-weight="700" fill="#667085">纯 BM25</text>')
    out.append(f'<text x="{rx+400}" y="{ry}" font-size="13" font-weight="700" fill="#667085">× 销量后</text>')
    out.append(f'<text x="{rx+556}" y="{ry}" font-size="13" font-weight="700" fill="#667085">标注</text>')
    for i, (doc, title, bm, biz, rel) in enumerate(BIZ):
        y = ry + 22 + i * rowh
        hot = rel == 3
        bg = "#fef2f2" if (hot and biz == 0.0) else ("#ffffff" if i % 2 == 0 else "#f8fafc")
        stroke = "#fca5a5" if (hot and biz == 0.0) else "#e4e7ec"
        out.append(f'<rect x="{rx}" y="{y}" width="590" height="{rowh-8}" rx="8" fill="{bg}" stroke="{stroke}"/>')
        out.append(f'<text x="{rx+14}" y="{y+24}" font-size="13" font-weight="700" fill="#1d4ed8">doc{doc}</text>')
        out.append(f'<text x="{rx+14}" y="{y+42}" font-size="12" fill="#667085">{title}</text>')
        # 纯 BM25 条
        w1 = 90 * (bm / 0.6988)
        out.append(f'<rect x="{rx+250}" y="{y+16}" width="{w1:.1f}" height="14" rx="3" fill="#1d4ed8"/>')
        out.append(f'<text x="{rx+250+w1+6:.1f}" y="{y+28}" font-size="12" fill="#172033">{bm:.3f}</text>')
        # 业务权重条
        w2 = 90 * (biz / 6.422)
        c2 = "#dc2626" if biz == 0.0 else "#f59e0b"
        out.append(f'<rect x="{rx+400}" y="{y+16}" width="{max(w2,2):.1f}" height="14" rx="3" fill="{c2}"/>')
        out.append(f'<text x="{rx+400+max(w2,2)+6:.1f}" y="{y+28}" font-size="12" fill="#172033">{biz:.3f}</text>')
        relcolor = {3: "#15803d", 2: "#65a30d", 1: "#a16207", 0: "#98a2b3"}[rel]
        out.append(f'<text x="{rx+566}" y="{y+29}" font-size="15" font-weight="700" fill="{relcolor}">{rel}</text>')

    out.append(f'<rect x="40" y="{H-140}" width="{W-80}" height="112" rx="8" fill="#f8fafc" stroke="#d0d5dd"/>')
    out.append(f'<text x="60" y="{H-110}" font-size="14" font-weight="700" fill="#172033">读图只记两句</text>')
    out.append(f'<text x="60" y="{H-84}" font-size="14" fill="#667085">'
               f'① doc12「手机屏幕上门维修」标注是 3（最相关），但销量为 0，log1p(0)=0，把它乘成了 0 分——'
               f'直接掉到最后一名。</text>')
    out.append(f'<text x="60" y="{H-58}" font-size="14" fill="#667085">'
               f'② doc1 是关键词堆砌的长标题，BM25 已经把它压到 0.392；'
               f'如果换成 TF-IDF，它和 doc0 一样是 0.535 分并列第一。</text>')
    out.append("</svg>")
    (HERE / "length-and-biz-weight.svg").write_text("\n".join(out), encoding="utf-8")


if __name__ == "__main__":
    fig_saturation()
    fig_biz()
    print("已生成 bm25-saturation.svg 与 length-and-biz-weight.svg")
