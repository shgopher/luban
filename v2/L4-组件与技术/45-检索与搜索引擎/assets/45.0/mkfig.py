#!/usr/bin/env python3
"""生成 45 概论的章节地图（一张静态 SVG）。

图里只放结构，不放数字：写入侧四步、查询侧四步、两侧共用的词表、两条支路（选型 / 地理）。
数字与实测在 45.1–45.3 的生产版；候选集合、命中条数这些数由 tools/examples/45-overview 跑出。

用法：python3 mkfig.py   （在 assets/45.0/ 目录下跑，无第三方依赖）
"""
from pathlib import Path

HERE = Path(__file__).parent

BG = "#fcfbf8"
INK = "#172033"
MUTED = "#667085"
LINE = "#d0d5dd"
BLUE = "#1d4ed8"
ORANGE = "#c2410c"
GREEN = "#16a34a"
RED = "#b42318"
PURPLE = "#7c3aed"

FONT = "-apple-system, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif"


def svg_open(w, h):
    return [f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" '
            f'viewBox="0 0 {w} {h}" font-family="{FONT}" role="img" '
            f'aria-label="第 45 章地图：写入侧分词建倒排再分片，查询侧同一套分词查表打分">',
            f'<rect width="{w}" height="{h}" fill="{BG}"/>']


def text(x, y, s, size=14, fill=INK, weight="400", anchor="start"):
    return (f'<text x="{x}" y="{y}" font-size="{size}" fill="{fill}" '
            f'font-weight="{weight}" text-anchor="{anchor}">{s}</text>')


def box(x, y, w, h, title, lines, stroke=LINE, fill="#ffffff", title_color=INK):
    out = [f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{fill}" '
           f'stroke="{stroke}" stroke-width="2"/>',
           text(x + 14, y + 26, title, 15, title_color, "700")]
    for i, ln in enumerate(lines):
        out.append(text(x + 14, y + 49 + i * 19, ln, 12.5, MUTED))
    return out


def arrow(x1, y1, x2, y2, color=MUTED, dash=None):
    d = f' stroke-dasharray="{dash}"' if dash else ""
    return [f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" '
            f'stroke-width="2"{d}/>',
            f'<polygon points="{x2},{y2} {x2 - 9},{y2 - 4.5} {x2 - 9},{y2 + 4.5}" fill="{color}"/>']


def main():
    W, H = 1220, 800
    out = svg_open(W, H)
    out += [text(40, 50, "第 45 章地图：写入侧编一张表，查询侧用同一张表", 26, INK, "700"),
            text(40, 82, "上半是写：分词 → 建倒排 → 切分片/副本/refresh，代价在建索引时一次付掉。", 14, MUTED),
            text(40, 104, "下半是读：同一套分词 → 查表取候选 → 打分取前 N。三段各有自己的失败形状，症状都是「搜不到」。", 14, MUTED)]

    # ---------- 写入侧 ----------
    out += [text(40, 158, "写入侧：一次建好，查的时候才快", 14, ORANGE, "700")]
    y1, h1 = 172, 108
    out += box(40, y1, 190, h1, "文档进来",
               ["商品标题、文章正文", "一条条写进索引"],
               stroke=LINE)
    out += arrow(236, y1 + h1 // 2, 262, y1 + h1 // 2)
    out += box(268, y1, 210, h1, "分词 · 45.1",
               ["切成 term（最小可查单位）", "词典 / 二元 / 整段"], stroke=BLUE, title_color=BLUE)
    out += arrow(484, y1 + h1 // 2, 510, y1 + h1 // 2)
    out += box(516, y1, 236, h1, "建倒排表 · 45.1",
               ["词 → [docID, tf, 位置]", "查词 O(log V + k)，不扫全库"], stroke=BLUE, title_color=BLUE)
    out += arrow(758, y1 + h1 // 2, 784, y1 + h1 // 2)
    out += box(790, y1, 390, h1, "切分片 · 副本 · refresh · 45.3",
               ["一份索引横着切几份放几台机器；每份多存几份扛读与容灾",
                "写完要等一次 refresh 才能被搜到（默认 1s），这是延迟换吞吐"],
               stroke=GREEN, title_color=GREEN)

    # ---------- 共用的词表 ----------
    out += [f'<rect x="268" y="304" width="484" height="58" rx="10" fill="#fff7ed" '
            f'stroke="#fdba74" stroke-width="2" stroke-dasharray="7 5"/>']
    out += [text(282, 328, "两侧共用同一份词表", 14, ORANGE, "700"),
            text(282, 350, "索引期怎么切，查询期就得怎么切；两侧不一致 = 明明有却搜不到", 12.5, MUTED)]
    out += arrow(373, 282, 373, 302, ORANGE, "6 4")
    out += arrow(373, 364, 373, 384, ORANGE, "6 4")

    # ---------- 查询侧 ----------
    out += [text(40, 406, "查询侧：一毫秒内要答完，每一步都在减候选", 14, BLUE, "700")]
    y2, h2 = 420, 108
    out += box(40, y2, 190, h2, "用户输入", ["「手机屏幕」", "人不会按你的词表说话"], stroke=LINE)
    out += arrow(236, y2 + h2 // 2, 262, y2 + h2 // 2)
    out += box(268, y2, 210, h2, "同一套分词 · 45.1",
               ["切成 [手机 屏幕]", "切错就查不到"], stroke=BLUE, title_color=BLUE)
    out += arrow(484, y2 + h2 // 2, 510, y2 + h2 // 2)
    out += box(516, y2, 236, h2, "查表取候选 · 45.1",
               ["词典里定位，读倒排列表", "拿到命中的 docID 集合"], stroke=BLUE, title_color=BLUE)
    out += arrow(758, y2 + h2 // 2, 784, y2 + h2 // 2)
    out += box(790, y2, 390, h2, "打分排序 · 45.2",
               ["BM25：词频饱和 + 长度归一；再叠字段权重、业务权重",
                "分高的在前，只返回前 N 条（其余候选全部丢掉）"],
               stroke=PURPLE, title_color=PURPLE)

    # ---------- 两条支路 ----------
    y3, h3 = 560, 104
    out += box(40, y3, 570, h3, "45.4 选型：换的不只是产品名",
               ["Elasticsearch / OpenSearch / Solr 底层都是 Lucene",
                "差别在许可证、托管方式、插件生态 —— 先看这两条再看功能"], stroke=LINE)
    out += box(630, y3, 550, h3, "45.5 地理：把二维压成一维",
               ["经纬度 → GeoHash 前缀 → 落进同一张倒排表",
                "先按格子圈候选、再按距离精算；边界上的店会漏，要查相邻 9 格"], stroke=LINE)

    # ---------- 三关 ----------
    out += [text(40, 706, "同一个症状，三个来源：三关各决定一件事", 15, INK, "700")]
    cells = [
        ("能找到几条", "分词与词表（45.1）", "「数据都在，一条也搜不到」", BLUE),
        ("谁排前面", "打分公式与权重（45.2）", "「都命中了，最该看的排第七」", PURPLE),
        ("写完多久能搜到", "refresh 与分片（45.3）", "「后台显示成功，用户搜不到」", GREEN),
    ]
    for i, (k, where, sym, c) in enumerate(cells):
        x = 40 + i * 388
        out.append(f'<rect x="{x}" y="720" width="364" height="62" rx="9" fill="#ffffff" stroke="{c}" stroke-width="1.8"/>')
        out.append(text(x + 14, 744, k, 14, c, "700"))
        out.append(text(x + 14, 766, where + "　·　" + sym, 11.5, MUTED))

    out.append("</svg>")
    (HERE / "chapter-map.svg").write_text("\n".join(out), encoding="utf-8")
    print("已生成 chapter-map.svg")


if __name__ == "__main__":
    main()
