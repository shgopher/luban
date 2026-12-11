#!/usr/bin/env python3
"""生成 45.4 的两张静态 SVG。

图 1 三层切分：三个产品共用同一个 Lucene 内核，分叉在「外壳」与「许可证」两层。
      图里的版本号与分数取自 cmp/main.go 的真实输出（ES 8.15.3 / OS 2.17.1 / Solr 9.7.0，同为 Lucene 9.11.1）。
图 2 换产品时要重接的三根线：查询参数名、生命周期接口、分布式协调。
      图里的 200 / 400 / 404 来自真实回显。

用法：python3 mkfig.py   （在 assets/45.4/ 目录下跑）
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


def box(x, y, w, h, title, lines, stroke=LINE, fill="#ffffff", title_color=INK, dash=None):
    d = f' stroke-dasharray="{dash}"' if dash else ""
    out = [f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{fill}" '
           f'stroke="{stroke}" stroke-width="2"{d}/>',
           text(x + 14, y + 26, title, 15, title_color, "700")]
    for i, ln in enumerate(lines):
        out.append(text(x + 14, y + 49 + i * 18, ln, 12.5, MUTED))
    return out


# ---------------- 图 1：三层切分 ----------------
def fig_layers():
    W, H = 1240, 700
    out = svg_open(W, H)
    out += [text(40, 48, "三个产品是一栋三层楼：内核同一层，分叉在上面两层", 26, INK, "700"),
            text(40, 78, "版本号与分数都是实测：三个 GET / 各自报 Lucene 9.11.1；同一批文档同一条 match 查询，ES 与 OpenSearch 逐位相同。", 13.5, MUTED)]

    # 第三层：许可证与生态
    out += [text(40, 122, "第 3 层 · 许可证与生态（决定「能不能嵌进你的产品」）", 15, PURPLE, "700")]
    out += box(40, 136, 380, 128, "Elasticsearch", [
        "发行包：Elastic License 2.0（实测 8.15.3 的 LICENSE.txt）",
        "源码：8.16 起 AGPLv3 / SSPL / ELv2 三选一",
        "生态：Beats / Logstash / Kibana / Elastic Cloud",
    ], PURPLE, "#f5f3ff", PURPLE)
    out += box(432, 136, 380, 128, "OpenSearch", [
        "Apache 2.0（实测容器里的 LICENSE.txt）",
        "2021 年从 ES 7.10.2 分叉，2024 移交",
        "Linux Foundation；AWS 托管最成熟",
    ], PURPLE, "#f5f3ff", PURPLE)
    out += box(824, 136, 376, 128, "Solr", [
        "Apache 2.0（实测容器里的 LICENSE.txt）",
        "Apache 顶级项目，比 ES 更早",
        "强项：与大数据栈的历史集成",
    ], PURPLE, "#f5f3ff", PURPLE)

    # 第二层：分布式外壳
    out += [text(40, 306, "第 2 层 · 分布式外壳与运维接口（决定「换产品时哪儿会断」）", 15, ORANGE, "700")]
    out += box(40, 320, 380, 150, "Elasticsearch", [
        "自带选主（多数派选主，见 45.3）",
        "生命周期：GET /_ilm/status → 200",
        "向量：dense_vector + query_vector",
        "分片：PUT /idx/_settings number_of_shards",
    ], ORANGE, "#fff7ed", ORANGE)
    out += box(432, 320, 380, 150, "OpenSearch", [
        "同一套选主与分片接口（同源）",
        "生命周期：/_plugins/_ism/*（/_ilm 回 400）",
        "向量：knn_vector + index.knn + vector",
        "自带 k-NN / ML / 安全等插件",
    ], ORANGE, "#fff7ed", ORANGE)
    out += box(824, 320, 376, 150, "Solr", [
        "SolrCloud + ZooKeeper（多一层要运维）",
        "单机模式没有 collection API（回 400）",
        "向量：DenseVectorField + {!knn} 语法",
        "配置走 schema.xml / managed-schema",
    ], ORANGE, "#fff7ed", ORANGE)

    # 第一层：内核
    out += box(40, 508, 1160, 118, "第 1 层 · Lucene 内核（三个产品共用同一份实现）", [
        "分词（Analyzer）· 倒排索引 · BM25 打分 · 段合并 · 向量索引（HNSW）——这一层的代码是 Lucene 的，不是三家的。",
        "实测证据：ES 8.15.3 / OpenSearch 2.17.1 / Solr 9.7.0 都报 lucene_version = 9.11.1；同一批 8 条文档、同一条 match 查询，",
        "文档 1 的分数是 0.4838701 / 0.4838701 / 0.2199410——前两个逐位相同，Solr 是同一个数乘 0.4545（= 1/(k1+1)）。",
    ], BLUE, "#eff6ff", BLUE)

    out += [text(40, 654, "读法：越往上越是「产品」，越往下越是「库」。换产品 = 换上面两层，第 1 层不动；所以「谁的检索更准」问的是第 1 层，三家没有区别。", 13, MUTED)]
    out += ['</svg>']
    (HERE / "three-layers.svg").write_text("\n".join(out))


# ---------------- 图 2：换产品要重接的三根线 ----------------
def fig_seams():
    W, H = 1240, 620
    out = svg_open(W, H)
    out += [text(40, 48, "换产品时，断的是这三根线——不是检索本身", 26, INK, "700"),
            text(40, 78, "同一条业务意图，三种写法。方框里的 200 / 400 / 404 都是本机真实回显。", 13.5, MUTED)]

    out += box(40, 112, 300, 110, "你的应用", [
        "只认「一段查询 + 一个索引名」",
        "以及「按天滚动、到期删除」这类需求",
    ], LINE, "#ffffff")

    out += box(420, 100, 380, 96, "① 查询参数名", [
        "ES：knn.query_vector",
        "OpenSearch：knn.vector（抄 ES 的 → 400）",
    ], RED, "#fef3f2", RED)
    out += box(420, 212, 380, 96, "② 生命周期接口", [
        "ES：GET /_ilm/status → 200",
        "OS：同一 URL → 400 no handler found",
    ], RED, "#fef3f2", RED)
    out += box(420, 324, 380, 96, "③ 分布式协调", [
        "ES / OS：进程自带选主",
        "Solr：SolrCloud 要 ZooKeeper，单机没 collection API",
    ], RED, "#fef3f2", RED)

    out += box(880, 100, 320, 320, "落到哪个接口上", [
        "① → POST /idx/_search",
        "   {knn:{field,query_vector,k}}",
        "",
        "② → /_ilm/*  或 /_plugins/_ism/*",
        "   （策略文件不能直接搬）",
        "",
        "③ → 自带选主 或 ZK 集群",
        "   （多一层要人维护）",
        "",
        "Solr 侧：POST /fp/_search → 404",
        "只能走 /solr/&lt;core&gt;/select?q=",
    ], LINE, "#ffffff")

    # 从「你的应用」右侧引一条竖线，再把三根分支接出去（否则二三两行的箭头是悬空的）
    out += [f'<line x1="340" y1="166" x2="340" y2="372" stroke="{MUTED}" stroke-width="2"/>']
    for y in (148, 260, 372):
        out += [f'<line x1="340" y1="{y}" x2="414" y2="{y}" stroke="{MUTED}" stroke-width="2"/>',
                f'<polygon points="414,{y} 405,{y-4.5} 405,{y+4.5}" fill="{MUTED}"/>']
        out += [f'<line x1="800" y1="{y}" x2="874" y2="{y}" stroke="{MUTED}" stroke-width="2"/>',
                f'<polygon points="874,{y} 865,{y-4.5} 865,{y+4.5}" fill="{MUTED}"/>']

    out += box(40, 480, 1160, 96, "第 1 层（Lucene 内核）不在这个图里，因为它不用重接", [
        "同一个 Lucene 版本下，分数逐位相同、排序一致：换产品能搬的是「排序指标」（NDCG、MRR），不能搬的是「写死的分数阈值」。",
        "反过来说，如果你只用到「分词 + 倒排 + BM25」这层，三家的差别就只剩上面这三根线的运维成本。",
    ], BLUE, "#eff6ff", BLUE)
    out += ['</svg>']
    (HERE / "seams.svg").write_text("\n".join(out))


if __name__ == "__main__":
    fig_layers()
    fig_seams()
    print("已生成 three-layers.svg / seams.svg")
