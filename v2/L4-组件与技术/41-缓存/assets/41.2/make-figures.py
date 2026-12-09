#!/usr/bin/env python3
"""生成 41.2 的三张静态图（无第三方依赖）。

用法：python3 v2/L4-组件与技术/41-缓存/assets/41.2/make-figures.py

数字来源：tools/examples/41.2-redis-two-level 的真实输出：
- L1 58ns、L2 70µs、DB 21.32ms；
- 写后 DEL L2 + PUBLISH，A/B 都收到失效；
- B 停掉订阅后，100ms 仍读到旧值；L1 TTL=1s 到期后回源拿到新值。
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


def box(x, y, w, h, title, lines, color, fill="#ffffff"):
    s = f'  <rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{fill}" stroke="{color}" stroke-width="2"/>\n'
    s += f'  <text x="{x + w / 2}" y="{y + 28}" font-size="16" font-weight="700" fill="{INK}" text-anchor="middle">{title}</text>\n'
    for i, line in enumerate(lines):
        s += f'  <text x="{x + w / 2}" y="{y + 52 + i * 20}" font-size="12.5" fill="{MUTED}" text-anchor="middle">{line}</text>\n'
    return s


def arrow(x1, y1, x2, y2, color=MUTED, dashed=False, bidir=False):
    dash = ' stroke-dasharray="6 5"' if dashed else ""
    return (f'  <line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" stroke-width="2"{dash}'
            f' marker-end="url(#arr)"/>\n')


def architecture():
    w, h = 1080, 640
    s = [head(w, h,
              "两级缓存：L1 在进程里，L2 与真相在进程外",
              "本机实测 L1 58ns、L2 70µs、DB 21.32ms；写路径先删 L2，再广播删所有实例的 L1")]
    s.append('  <defs><marker id="arr" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#667085"/></marker>'
             '<marker id="arrRed" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#b45309"/></marker></defs>\n')

    s.append(box(60, 150, 260, 130, "Pod A", ["L1：LRU + TTL(1s)", "命中 58ns"], BLUE, "#eef2ff"))
    s.append(box(60, 390, 260, 130, "Pod B", ["L1：LRU + TTL(1s)", "各自一份副本"], BLUE, "#eef2ff"))
    s.append(box(470, 250, 230, 170, "Redis L2", ["共享一份", "命中 70µs", "TTL 30s"], TEAL, "#ecfdf5"))
    s.append(box(850, 250, 180, 170, "数据库", ["唯一真相", "回源 21.32ms"], DANGER, "#fef2f2"))

    # 读路径
    s.append(arrow(320, 215, 468, 290))
    s.append(arrow(320, 455, 468, 380))
    s.append(arrow(700, 315, 848, 315))
    s.append(f'  <text x="706" y="300" font-size="12" fill="{MUTED}">L2 miss，回源</text>\n')
    s.append(arrow(848, 355, 702, 355))
    s.append(f'  <text x="706" y="378" font-size="12" fill="{MUTED}">回填</text>\n')

    # 失效广播
    s.append(arrow(468, 300, 322, 235, WARN, dashed=True))
    s.append(arrow(468, 360, 322, 455, WARN, dashed=True))
    s.append(f'  <text x="350" y="330" font-size="12.5" font-weight="600" fill="{WARN}">PUBLISH 失效</text>\n')

    s.append(f'  <text x="60" y="120" font-size="13" fill="{MUTED}">读：请求先到本实例 L1 → 未命中查 L2 → 再未命中回源 DB，并逐层回填。</text>\n')
    s.append(f'  <text x="60" y="590" font-size="13" fill="{INK}">写：先写 DB，再 DEL L2，最后 PUBLISH；A、B 收到消息各自删 L1，没收到的靠 TTL 过期兜底。</text>\n')
    s.append("</svg>\n")
    (OUT / "two-level-architecture.svg").write_text("".join(s), encoding="utf-8")


def invalidation():
    w, h = 1080, 620
    x0, x1 = 110, 980
    tmax = 1100.0

    def X(t):
        return x0 + (x1 - x0) * t / tmax

    s = [head(w, h,
              "写后失效：广播到了就立刻删，漏了就等 TTL",
              "示例：写 DB 21ms → DEL L2 → PUBLISH；B 停掉订阅后 100ms 仍读到旧值，1s TTL 到期才回源")]
    s.append('  <defs><marker id="arr2" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#667085"/></marker></defs>\n')

    # 第一行：广播正常
    y1 = 300
    s.append(f'  <text x="60" y="150" font-size="17" font-weight="700" fill="{INK}">广播正常：A、B 都收到</text>\n')
    s.append(f'  <line x1="{x0}" y1="{y1}" x2="{x1}" y2="{y1}" stroke="{GRID}" stroke-width="2"/>\n')
    for t in (0, 500, 1000):
        s.append(f'  <line x1="{X(t)}" y1="{y1}" x2="{X(t)}" y2="{y1 + 7}" stroke="{GRID}" stroke-width="2"/>\n')
        s.append(f'  <text x="{X(t)}" y="{y1 + 28}" font-size="12" fill="{MUTED}" text-anchor="middle">{t}ms</text>\n')
    s.append(f'  <circle cx="{X(0)}" cy="{y1}" r="6" fill="{BLUE}"/>\n')
    s.append(f'  <text x="{X(0) + 10}" y="{y1 - 48}" font-size="12.5" fill="{MUTED}">0–22ms：写 DB（21ms）→ DEL L2 → PUBLISH</text>\n')
    s.append(f'  <circle cx="{X(23)}" cy="{y1}" r="6" fill="{TEAL}"/>\n')
    s.append(f'  <text x="{X(23) + 10}" y="{y1 - 20}" font-size="12.5" fill="{TEAL}">A/B 删 L1（约 1ms）</text>\n')
    s.append(f'  <text x="{X(150)}" y="{y1 + 60}" font-size="13" fill="{INK}">之后读：L1 miss → L2/DB 拿到新值</text>\n')

    # 第二行：B 漏掉广播
    y2 = 510
    s.append(f'  <text x="60" y="390" font-size="17" font-weight="700" fill="{INK}">B 漏掉广播：只能等 TTL</text>\n')
    s.append(f'  <line x1="{x0}" y1="{y2}" x2="{x1}" y2="{y2}" stroke="{GRID}" stroke-width="2"/>\n')
    for t in (0, 500, 1000):
        s.append(f'  <line x1="{X(t)}" y1="{y2}" x2="{X(t)}" y2="{y2 + 7}" stroke="{GRID}" stroke-width="2"/>\n')
        s.append(f'  <text x="{X(t)}" y="{y2 + 28}" font-size="12" fill="{MUTED}" text-anchor="middle">{t}ms</text>\n')
    s.append(f'  <circle cx="{X(0)}" cy="{y2}" r="6" fill="{BLUE}"/>\n')
    s.append(f'  <text x="{X(0) + 10}" y="{y2 - 48}" font-size="12.5" fill="{MUTED}">同样写：DB → DEL L2 → PUBLISH（B 没收到）</text>\n')
    s.append(f'  <circle cx="{X(100)}" cy="{y2}" r="6" fill="{WARN}"/>\n')
    s.append(f'  <text x="{X(100) + 10}" y="{y2 - 20}" font-size="12.5" fill="{WARN}">B 读 L1：仍是旧值 89</text>\n')
    s.append(f'  <line x1="{X(1000)}" y1="{y2 - 60}" x2="{X(1000)}" y2="{y2 + 50}" stroke="{DANGER}" '
             f'stroke-width="2" stroke-dasharray="6 4"/>\n')
    s.append(f'  <text x="{X(1000) - 8}" y="{y2 - 70}" font-size="12.5" font-weight="600" fill="{DANGER}" text-anchor="end">'
             f'L1 TTL 1s 到期</text>\n')
    s.append(f'  <circle cx="{X(1021)}" cy="{y2}" r="6" fill="{TEAL}"/>\n')
    s.append(f'  <text x="{X(1021) - 8}" y="{y2 + 66}" font-size="12.5" fill="{TEAL}" text-anchor="end">'
             f'TTL 到期后回源：79（21.5ms）</text>\n')

    s.append(f'  <text x="60" y="600" font-size="13" fill="{INK}">结论：广播把不一致窗口从「TTL 长度」压到「一条消息的延迟」；TTL 只负责兜住广播丢失与实例重启。</text>\n')
    s.append("</svg>\n")
    (OUT / "invalidation-window.svg").write_text("".join(s), encoding="utf-8")


def logical_single():
    w, h = 1080, 620
    s = [head(w, h,
              "Redis 集群：逻辑上是一台，物理上是 N 台",
              "业务代码只看见一个 Client；槽位路由、MOVED 重试、主从切换都在客户端和集群内部完成")]
    s.append('  <defs><marker id="arr3" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
             '<path d="M 0 0 L 10 5 L 0 10 z" fill="#667085"/></marker></defs>\n')

    s.append(f'  <text x="50" y="116" font-size="13" fill="{MUTED}">新同事的疑问：配置里有 6 个地址，我要自己算 key 在哪个节点吗？</text>\n')

    s.append(box(50, 160, 240, 130, "业务代码", ["rdb.Get(ctx, key)", "rdb.Set(ctx, key, v)", "只认一个 Client"], BLUE, "#eef2ff"))
    s.append(box(350, 135, 300, 190, "Redis 客户端（在进程里）",
                 ["CRC16(key) mod 16384 → 槽", "查路由表：这个槽归谁", "MOVED / 超时 → 刷新重试", "主从切换 → 更新路由"],
                 WARN, "#fffbeb"))

    nodes = [("Node A（主）", "槽 0–5460"), ("Node B（主）", "槽 5461–10922"), ("Node C（主）", "槽 10923–16383")]
    for i, (title, slots) in enumerate(nodes):
        y = 120 + i * 130
        s.append(box(730, y, 280, 100, title, [slots, "从库：异步复制，可升主"], TEAL, "#ecfdf5"))

    s.append(arrow(290, 225, 348, 215))
    s.append(arrow(650, 190, 728, 170))
    s.append(arrow(650, 235, 728, 300))
    s.append(arrow(650, 285, 728, 430))

    s.append(f'  <text x="60" y="548" font-size="13" fill="{INK}">逻辑视图：一个地址、一个 Client、一组 Get/Set——容量更大、更不容易挂的「一台 Redis」。</text>\n')
    s.append(f'  <text x="60" y="574" font-size="13" fill="{INK}">物理视图：N 个主节点 + N 个从库 + 一张客户端路由表 + 一次异步复制；多 key 操作、热点 key、切主丢写都从这里冒出来。</text>\n')
    s.append("</svg>\n")
    (OUT / "logical-single-redis.svg").write_text("".join(s), encoding="utf-8")


if __name__ == "__main__":
    architecture()
    invalidation()
    logical_single()
    print("wrote", OUT / "two-level-architecture.svg")
    print("wrote", OUT / "invalidation-window.svg")
    print("wrote", OUT / "logical-single-redis.svg")
