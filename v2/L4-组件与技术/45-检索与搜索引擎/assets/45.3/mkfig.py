#!/usr/bin/env python3
"""生成 45.3 的两张静态 SVG。

图 1 写一条文档的生命周期：哪一步决定「能不能搜到」，哪一步决定「会不会丢」。
图 2 分片与副本落点、查询扇出、挂一台机器之后的样子。

图里的分片/副本落点取自 es/main.go 第 1 步的真实 _cat/shards 输出（3 主 3 副、3 个节点）。

用法：python3 mkfig.py   （在 assets/45.3/ 目录下跑）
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

FONT = ("-apple-system, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif")


def svg_open(w, h):
    return [f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" '
            f'viewBox="0 0 {w} {h}" font-family="{FONT}">',
            f'<rect width="{w}" height="{h}" fill="{BG}"/>']


def text(x, y, s, size=14, fill=INK, weight="400", anchor="start"):
    return (f'<text x="{x}" y="{y}" font-size="{size}" fill="{fill}" '
            f'font-weight="{weight}" text-anchor="{anchor}">{s}</text>')


def box(x, y, w, h, title, lines, stroke=LINE, fill="#ffffff", title_color=INK):
    out = [f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{fill}" '
           f'stroke="{stroke}" stroke-width="2"/>',
           text(x + 14, y + 26, title, 15, title_color, "700")]
    for i, ln in enumerate(lines):
        out.append(text(x + 14, y + 50 + i * 19, ln, 12.5, MUTED))
    return out


def arrow(x1, y1, x2, y2, color=MUTED, dash=None):
    d = f' stroke-dasharray="{dash}"' if dash else ""
    return [f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" '
            f'stroke-width="2"{d}/>',
            f'<polygon points="{x2},{y2} {x2-9},{y2-4.5} {x2-9},{y2+4.5}" fill="{color}"/>']


# ---------------- 图 1 ----------------
def fig_lifecycle():
    W, H = 1220, 720
    out = svg_open(W, H)
    out += [text(40, 50, "一条文档进来，五步之后才能被搜到", 26, INK, "700"),
            text(40, 82, "上半条是写入链路（协调节点 → 主分片 → 段 → 落盘）；下半条把两个常被混在一起的问题拆开：", 14, MUTED),
            text(40, 104, "「写完能不能立刻搜到」由 refresh 决定，「会不会丢」由 translog 决定。两者互不影响。", 14, MUTED)]

    boxes = [
        ("① 路由", ["按 _id 算哈希", "→ 落到唯一一个", "主分片", "", "这一步不涉及", "其它分片"], PURPLE),
        ("② 进缓冲", ["写内存 buffer", "同时追加 translog", "", "此刻：搜不到", "但重启不丢"], ORANGE),
        ("③ refresh", ["buffer 刷成", "一个新段", "默认每 1s 一次", "", "此刻：能搜到了"], GREEN),
        ("④ 段合并", ["后台把小段并成", "大段（默认每层", "≤10 段并 1 段）", "", "此刻：写放大", "正在发生"], BLUE),
        ("⑤ flush", ["段落盘 + 清", "translog", "", "此刻：恢复时要", "重放的日志变少"], MUTED),
    ]
    x, y, w, h = 40, 150, 200, 150
    for i, (t, lines, color) in enumerate(boxes):
        bx = x + i * 240
        out += box(bx, y, w, h, t, lines, stroke=color, title_color=color)
        if i < 4:
            out += arrow(bx + w + 6, y + h // 2, bx + w + 32, y + h // 2)

    # 两条判据
    out += [f'<rect x="40" y="330" width="1140" height="120" rx="10" fill="#f8fafc" stroke="{LINE}"/>']
    out += [text(60, 360, "「现在能不能搜到？」", 15, GREEN, "700"),
            text(60, 386, "只看 ③ refresh 有没有跑过。1s 的 refresh 意味着最多晚 1 秒；但它不改数据，只是让已写的内容变得可搜索。", 13, MUTED),
            text(60, 408, "把 refresh_interval 设成 -1（关掉）或 30s，搜索就看不到最近这段时间写的东西——数据在，只是看不见。", 13, MUTED),
            text(60, 434, "对应设置：index.refresh_interval（dynamic，可在线改）", 12.5, INK)]
    out += [f'<rect x="40" y="462" width="1140" height="120" rx="10" fill="#fffaf5" stroke="#fed7aa" />']
    out += [text(60, 492, "「现在会不会丢？」", 15, ORANGE, "700"),
            text(60, 518, "只看 ② 的 translog 写没写成功、以及有几个副本收到了。refresh 慢、甚至关掉，都不影响持久性：", 13, MUTED),
            text(60, 540, "进程崩了重启，ES 会重放 translog；机器整台挂了，就要靠副本。所以「副本=0」等于「这台机器挂了这份数据就没了」。", 13, MUTED),
            text(60, 566, "对应设置：index.number_of_replicas（dynamic，可在线改，但改大要等副本重建）", 12.5, INK)]

    # 段合并示意
    out += [text(40, 626, "段合并长什么样：refresh 每跑一次就多一个小段，合并线程再把它们并成大段", 14, INK, "600")]
    sx = 60
    for i in range(6):
        out.append(f'<rect x="{sx + i*52}" y="646" width="44" height="26" rx="4" fill="#dbeafe" stroke="{BLUE}" stroke-width="1.5"/>')
        out.append(text(sx + i * 52 + 22, 664, "小", 11, BLUE, anchor="middle"))
    out += arrow(sx + 6 * 52 + 8, 659, sx + 6 * 52 + 68, 659, BLUE)
    out.append(f'<rect x="{sx + 6*52 + 80}" y="640" width="150" height="38" rx="6" fill="#bfdbfe" stroke="{BLUE}" stroke-width="2"/>')
    out.append(text(sx + 6 * 52 + 155, 664, "一个大段", 13, BLUE, "700", "middle"))
    out += [text(sx + 6 * 52 + 250, 658, "合并会把同一份数据读出来再写回去 —— 这就是「写放大」的来源；", 13, MUTED),
            text(sx + 6 * 52 + 250, 678, "refresh 越勤，小段越多，合并线程越忙。", 13, MUTED)]
    out.append("</svg>")
    (HERE / "write-lifecycle.svg").write_text("\n".join(out), encoding="utf-8")


# ---------------- 图 2 ----------------
def fig_shards():
    W, H = 1220, 700
    out = svg_open(W, H)
    out += [text(40, 50, "3 主 3 副放在 3 台机器上：同一个分片的主与副本一定在不同机器", 26, INK, "700"),
            text(40, 82, "落点来自真实 _cat/shards 输出。查询打到每个分片（主或副本都行），写入只进主分片。", 14, MUTED)]

    nodes = [("node-a", 40), ("node-b", 420), ("node-c", 800)]
    placement = {
        0: {"p": "node-b", "r": "node-c"},
        1: {"p": "node-c", "r": "node-a"},
        2: {"p": "node-a", "r": "node-b"},
    }
    for name, x in nodes:
        out.append(f'<rect x="{x}" y="112" width="340" height="190" rx="12" fill="#ffffff" stroke="{LINE}" stroke-width="2"/>')
        out.append(text(x + 16, 140, name, 16, INK, "700"))
        out.append(text(x + 16, 160, "一个 ES 进程 + 一份数据目录", 12, MUTED))
        slot = 0
        for shard, m in placement.items():
            for role in ("p", "r"):
                if m[role] == name:
                    by = 176 + slot * 56
                    fill = "#eff6ff" if role == "p" else "#f0fdf4"
                    stroke = BLUE if role == "p" else GREEN
                    out.append(f'<rect x="{x+16}" y="{by}" width="308" height="46" rx="8" fill="{fill}" stroke="{stroke}" stroke-width="1.8"/>')
                    out.append(text(x + 30, by + 22, f"分片 {shard} · {'主' if role == 'p' else '副本'}", 13.5, stroke, "700"))
                    hint = "接收写入 + 参与查询" if role == "p" else "同一份数据的拷贝，只分担查询"
                    out.append(text(x + 30, by + 39, hint, 11.5, MUTED))
                    slot += 1

    # 协调节点 + 扇出
    out += [f'<rect x="40" y="330" width="230" height="86" rx="10" fill="#f5f3ff" stroke="{PURPLE}" stroke-width="2"/>']
    out += [text(58, 360, "协调节点", 15, PURPLE, "700"),
            text(58, 384, "接收查询、分发、归并", 12.5, MUTED),
            text(58, 402, "自己一般不存数据", 12.5, MUTED)]
    out += arrow(272, 373, 336, 373, PURPLE)
    out.append(f'<rect x="340" y="330" width="840" height="86" rx="10" fill="#ffffff" stroke="{PURPLE}" '
               f'stroke-width="1.5" stroke-dasharray="6 4"/>')
    out += [text(358, 360, "查询扇出（scatter / gather）", 15, PURPLE, "700"),
            text(358, 384, "每个分片在本地算完 top-10，把「文档 + 分数」交回协调节点重排；分片越多，交回的候选越多、归并越慢。", 12.5, MUTED),
            text(358, 402, "写一条只走一个主分片；查一条要走全部分片 —— 这就是「加副本能提读、不能提写」的原因。", 12.5, MUTED)]

    # 下半：挂一台之后
    out += [text(40, 466, "挂掉 node-c 之后：一份数据有几份，决定这一片还能不能读", 16, INK, "700")]
    out += [f'<rect x="40" y="482" width="1140" height="150" rx="10" fill="#fef2f2" stroke="#fecaca"/>']
    rows = [
        ("副本 = 1", "分片 1 的主在 node-c 上，但副本在 node-a 上，被提升成新主 → 3 个分片仍齐，查询、写入都照常", GREEN),
        ("副本 = 0", "这个分片唯一的那份就在 node-c 上 → 分片不可用，查询缺一片（_shards.failed ≥ 1），集群 health 变 red", RED),
    ]
    for i, (k, v, c) in enumerate(rows):
        yy = 516 + i * 46
        out.append(text(60, yy, k, 14, c, "700"))
        out.append(text(150, yy, v, 13, MUTED))
    out.append(text(60, 596, "health=yellow：副本缺、主分片齐（能读能写）；red：有主分片缺（那一片读不到）。", 12.5, MUTED))
    out.append(text(60, 616, "「3 台机器」还有第二层含义：master 选举要多数派，3 台挂 1 台还剩 2/3，集群还能选出主。", 12.5, MUTED))
    out.append("</svg>")
    (HERE / "shards-and-fanout.svg").write_text("\n".join(out), encoding="utf-8")


if __name__ == "__main__":
    fig_lifecycle()
    fig_shards()
    print("已生成 write-lifecycle.svg 与 shards-and-fanout.svg")
