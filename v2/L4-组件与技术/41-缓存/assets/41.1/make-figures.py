#!/usr/bin/env python3
"""生成 41.1 的两张静态图（无第三方依赖，坐标由正文与示例输出直接算）。

用法：python3 v2/L4-组件与技术/41-缓存/assets/41.1/make-figures.py
输出：write-paths.svg、write-behind-window.svg

数字来源：tools/examples/41.1-cache-patterns 的模拟延迟与真实输出。
- DB 1.0ms、缓存 0.1ms：示例里的 dbLatency / cacheLatency；
- 写回演示用 200ms 刷盘间隔、100 条写、第 50ms 崩溃，输出「待刷 100 / 查不到 100」；
- 四个模式的一次写路径与 ① 段输出一一对应（DB 写 1 次、缓存写或删 1 次、写回 0 次）。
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


def box(x, y, w, h, title, sub, color, fill="#ffffff"):
    s = f'  <rect x="{x}" y="{y}" width="{w}" height="{h}" rx="8" fill="{fill}" stroke="{color}" stroke-width="2"/>\n'
    s += f'  <text x="{x + w / 2}" y="{y + 26}" font-size="15" font-weight="600" fill="{INK}" text-anchor="middle">{title}</text>\n'
    if sub:
        s += f'  <text x="{x + w / 2}" y="{y + 46}" font-size="12" fill="{MUTED}" text-anchor="middle">{sub}</text>\n'
    return s


def arrow(x1, y1, x2, y2, color=MUTED, dashed=False):
    dash = ' stroke-dasharray="6 5"' if dashed else ""
    return (f'  <line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" stroke-width="2"{dash}'
            f' marker-end="url(#arr)"/>\n')


def write_paths():
    w, h = 1080, 760
    s = [head(w, h,
              "一次读写，四种模式把“返回”放在哪",
              "DB 操作 1.0ms、缓存操作 0.1ms（模拟值）；前三行是写，最后一行是读")]
    s.append('  <defs><marker id="arr" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#667085"/></marker></defs>\n')

    rows = [
        ("Cache-Aside", "写库 → 删缓存 → 返回", [
            ("应用", "发起写", BLUE),
            ("DB 写", "1.0ms，先落盘", TEAL),
            ("缓存删", "0.1ms，删掉旧副本", WARN),
            ("返回", "1.1ms，此时库是新的", MUTED),
        ], None),
        ("Write-Through", "写库 → 写缓存 → 返回", [
            ("应用", "发起写", BLUE),
            ("DB 写", "1.0ms，先落盘", TEAL),
            ("缓存写", "0.1ms，同步写新值", WARN),
            ("返回", "1.1ms，缓存也是新的", MUTED),
        ], None),
        ("Write-Behind", "只写缓存 → 立即返回", [
            ("应用", "发起写", BLUE),
            ("缓存写", "0.1ms，标脏", WARN),
            ("返回", "0.1ms，不等数据库", DANGER),
        ], "后台：按刷盘间隔批量写 DB（本例 50ms），每条 1.0ms；这段时间崩溃就丢"),
        ("Read-Through", "读路径：miss 由缓存层加载", [
            ("应用", "只调 Get", BLUE),
            ("缓存层", "miss 时调 loader", MUTED),
            ("DB 读", "1.0ms，加载", TEAL),
            ("回填 + 返回", "0.1ms，下次命中", WARN),
        ], None),
    ]

    y = 140
    for name, cap, boxes, note in rows:
        s.append(f'  <text x="40" y="{y}" font-size="18" font-weight="700" fill="{INK}">{name}</text>\n')
        s.append(f'  <text x="40" y="{y + 24}" font-size="13" fill="{MUTED}">{cap}</text>\n')
        x = 300
        for i, (t, sub, color) in enumerate(boxes):
            s.append(box(x, y - 34, 150, 62, t, sub, color))
            if i:
                s.append(arrow(x - 24, y - 3, x - 2, y - 3))
            x += 174
        if note:
            s.append(f'  <text x="300" y="{y + 68}" font-size="13" fill="{DANGER}">{note}</text>\n')
            s.append(f'  <text x="300" y="{y + 90}" font-size="12.5" fill="{MUTED}">'
                     f'崩溃丢数窗口 = 一个刷盘间隔；本行一次写碰 DB 0 次、缓存 1 次</text>\n')
        y += 150 if note else 130

    s.append('  <text x="40" y="726" font-size="13" fill="{0}">'
             '图里每行的第一格是调用方，最后一格是“调用返回”的时刻；写回是唯一一行“返回”在 DB 之前。</text>\n'.format(MUTED))
    s.append("</svg>\n")
    (OUT / "write-paths.svg").write_text("".join(s), encoding="utf-8")


def write_behind_window():
    w, h = 1080, 480
    x0, x1 = 100, 960
    tmax = 260.0

    def X(t):
        return x0 + (x1 - x0) * t / tmax

    s = [head(w, h,
              "写回的崩溃窗口：第 50ms 崩溃，100 条只存在于缓存",
              "示例 ④：刷盘间隔 200ms；100 条写在 0–10ms 内完成，进程在第 50ms 被杀，数据库里 0 条")]
    s.append('  <defs><marker id="arr2" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#667085"/></marker></defs>\n')

    axis_y = 330
    s.append(f'  <line x1="{x0}" y1="{axis_y}" x2="{x1}" y2="{axis_y}" stroke="{GRID}" stroke-width="2"/>\n')
    for t in range(0, 261, 50):
        x = X(t)
        s.append(f'  <line x1="{x}" y1="{axis_y}" x2="{x}" y2="{axis_y + 8}" stroke="{GRID}" stroke-width="2"/>\n')
        s.append(f'  <text x="{x}" y="{axis_y + 28}" font-size="12" fill="{MUTED}" text-anchor="middle">{t}ms</text>\n')

    # 写窗口
    s.append(f'  <rect x="{X(0)}" y="180" width="{X(10) - X(0)}" height="110" fill="#fef3c7" stroke="{WARN}" stroke-width="2"/>\n')
    s.append(f'  <text x="{X(0)}" y="165" font-size="13" font-weight="600" fill="{WARN}">0–10ms：100 条写只进缓存</text>\n')

    # 丢失窗口
    s.append(f'  <rect x="{X(10)}" y="180" width="{X(200) - X(10)}" height="110" fill="#fee2e2" fill-opacity="0.55" '
             f'stroke="{DANGER}" stroke-width="1.5" stroke-dasharray="6 5"/>\n')
    s.append(f'  <text x="{(X(10) + X(200)) / 2}" y="215" font-size="14" font-weight="600" fill="{DANGER}" text-anchor="middle">'
             f'崩溃窗口：100 条从未进数据库</text>\n')
    s.append(f'  <text x="{(X(10) + X(200)) / 2}" y="237" font-size="12.5" fill="{MUTED}" text-anchor="middle">'
             f'只要在 200ms 第一次刷盘前崩溃，这 100 条就没了</text>\n')

    # 崩溃点
    s.append(f'  <line x1="{X(50)}" y1="130" x2="{X(50)}" y2="{axis_y}" stroke="{DANGER}" stroke-width="2.5"/>\n')
    s.append(f'  <text x="{X(50) + 10}" y="150" font-size="14" font-weight="700" fill="{DANGER}">第 50ms 崩溃</text>\n')
    s.append(f'  <text x="{X(50) + 10}" y="170" font-size="12" fill="{MUTED}">库里查不到这 100 条（示例输出）</text>\n')

    # 刷盘点
    s.append(f'  <line x1="{X(200)}" y1="150" x2="{X(200)}" y2="{axis_y}" stroke="{TEAL}" stroke-width="2" stroke-dasharray="6 4"/>\n')
    s.append(f'  <text x="{X(200) + 8}" y="170" font-size="13" font-weight="600" fill="{TEAL}">200ms 第一次刷盘</text>\n')
    s.append(f'  <text x="{X(200) + 8}" y="190" font-size="12" fill="{MUTED}">不崩的话，这 100 条在这里落库</text>\n')

    # 状态条
    s.append(f'  <text x="{x0}" y="400" font-size="13" fill="{MUTED}">缓存：</text>\n')
    s.append(f'  <text x="{x0 + 60}" y="400" font-size="13" fill="{INK}">第 10ms 起有 100 条“已支付”（内存里）</text>\n')
    s.append(f'  <text x="{x0}" y="428" font-size="13" fill="{MUTED}">数据库：</text>\n')
    s.append(f'  <text x="{x0 + 60}" y="428" font-size="13" fill="{DANGER}">第 50ms 崩溃时 0 条；进程重启后这 100 条订单仍是“待支付”</text>\n')
    s.append("</svg>\n")
    (OUT / "write-behind-window.svg").write_text("".join(s), encoding="utf-8")


if __name__ == "__main__":
    write_paths()
    write_behind_window()
    print("wrote", OUT / "write-paths.svg")
    print("wrote", OUT / "write-behind-window.svg")
