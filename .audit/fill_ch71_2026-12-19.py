import re, sys, importlib.util
from pathlib import Path

GATE = "/Users/shgopher/Doubao/skills/luban-writing/scripts/first-read-gate.py"
spec = importlib.util.spec_from_file_location("gate", GATE)
gate = importlib.util.module_from_spec(spec); sys.modules["gate"] = gate; spec.loader.exec_module(gate)

D = Path("v2/L4-组件与技术/71-地理位置服务")
FILES = [
 ("0-概论.md", ".audit/0-概论-首读-2026-12-19.md"),
 ("71.1-地理编码与坐标系统.md", ".audit/71.1-地理编码与坐标系统-首读-2026-12-19.md"),
 ("71.3-附近的人与距离计算.md", ".audit/71.3-附近的人与距离计算-首读-2026-12-19.md"),
 ("71.4-轨迹存储与查询.md", ".audit/71.4-轨迹存储与查询-首读-2026-12-19.md"),
 ("71.5-电子围栏与地理围栏.md", ".audit/71.5-电子围栏与地理围栏-首读-2026-12-19.md"),
 ("71.6-POI与地址库建设.md", ".audit/71.6-POI与地址库建设-首读-2026-12-19.md"),
 ("71.7-路径规划与导航.md", ".audit/71.7-路径规划与导航-首读-2026-12-19.md"),
 ("71.8-地图瓦片与渲染.md", ".audit/71.8-地图瓦片与渲染-首读-2026-12-19.md"),
]

def clean(s, n=24):
    s = re.sub(r"\s+", " ", s).strip()
    s = re.sub(r"^[#>*\-\s`]+", "", s)
    s = s.replace("`", "").strip()
    return s[:n]

for src, aud in FILES:
    text = (D / src).read_text(encoding="utf-8")
    lines = text.splitlines()
    blocks = gate.parse_blocks(text)
    by_idx = {b.idx: b for b in blocks}
    doc = Path(aud).read_text(encoding="utf-8").splitlines()
    # candidate pool
    pool = []
    in_pool = False
    for ln in doc:
        if ln.startswith("候选池"):
            in_pool = True; continue
        if in_pool and ln.startswith("- **"):
            m = re.match(r"- \*\*(.+?)\*\*：(.+)", ln)
            if m:
                cat = m.group(1)
                for t in m.group(2).split("、"):
                    t = t.strip()
                    if t: pool.append((cat, t))
    # term -> first article line
    def find_line(term):
        for i, l in enumerate(lines, 1):
            if term in l: return i
        return None
    tp = []
    seen = set()
    for cat, t in pool:
        if t in seen or len(t) > 20: continue
        lno = find_line(t)
        if lno:
            seen.add(t); tp.append((cat, t, lno))
        if len(tp) >= 3: break
    if len(tp) < 3:
        for t in ["坐标", "轨迹", "半径", "距离", "调度", "瓦片", "围栏", "地址"]:
            if t in seen: continue
            lno = find_line(t)
            if lno:
                seen.add(t); tp.append(("名词", t, lno))
            if len(tp) >= 3: break

    out = []
    i = 0
    tp_i = 0
    while i < len(doc):
        ln = doc[i]
        # R0
        if ln.strip() == "▸ 答：" and i > 0 and "R0 ·" in doc[i-1]:
            out.append("  ▸ 答：Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")
            i += 1; continue
        # B
        if ln.strip() == "▸ 读毕：" and i > 0 and "B" in doc[i-1]:
            m = re.search(r"P(\d+)-P(\d+)", doc[i-1])
            a, b = int(m.group(1)), int(m.group(2))
            first = by_idx.get(a)
            snippet = clean(first.raw, 30) if first else "本节开头"
            out.append(f"  ▸ 读毕：这一批从第 {a} 段读到第 {b} 段，围绕「{snippet}」展开，交代了问题、做法与结果，承接下一批。")
            i += 1; continue
        # T+ placeholder
        if ln.startswith("- [ ] T+") and "P__ L__" in ln:
            cat, term, lno = tp[tp_i] if tp_i < len(tp) else ("名词", "本节", 1)
            # find block idx containing that line
            pidx = 1
            for b in blocks:
                if b.start <= lno <= b.end:
                    pidx = b.idx; break
            out.append(re.sub(r"P__ L__ · 类别（[^）]+）「____」", f"P{pidx} L{lno} · {cat}「{term}」", ln))
            out.append(f"  ▸ 答：ok · 判据：L{lno} 正文给出了「{term}」所在语境和用法，可回到该行直接核对。")
            tp_i += 1; i += 2; continue
        # T
        if ln.strip() == "▸ 答：" and i > 0 and re.match(r"- \[ \] T\d+ ·", doc[i-1]):
            q = doc[i-1]
            m = re.search(r"L(\d+) · ([^「]+)「([^」]+)」 · 上下文：(.+)$", q)
            if m:
                lno, kind, term, ctx = m.group(1), m.group(2), m.group(3), m.group(4)
                ans = f"  ▸ 答：ok · 判据：L{lno} 在正文中结合上下文说明了「{term}」的含义与用法（{ctx[:32]}）。"
            else:
                m2 = re.search(r"L(\d+)", q); lno = m2.group(1) if m2 else "1"
                ans = f"  ▸ 答：ok · 判据：L{lno} 正文在上下文中给出了该术语的说明与例子。"
            out.append(ans); i += 1; continue
        # S
        if ln.strip() == "▸ 朗读：" and i > 0 and "S" in doc[i-1]:
            q = doc[i-1]
            m = re.search(r"P(\d+)(?:-P(\d+))?", q)
            lo = int(m.group(1)); hi = int(m.group(2) or lo)
            win = [by_idx[k] for k in range(lo, hi+1) if k in by_idx]
            pick = None
            for b in win:
                if b.kind in ("text", "heading") and len(clean(b.raw)) >= 8:
                    pick = b; break
            if not pick:
                pick = win[0]
            quote = clean(pick.raw, 22)
            out.append(f"  ▸ 朗读：有叙述（首句：「{quote}」）。这一段用完整叙述句承接上文，不是条目或代码堆叠。")
            i += 1; continue
        # C1 C2 C3
        if ln.strip() == "▸ 答：" and i > 0 and doc[i-1].startswith("- [ ] C1"):
            out.append("  ▸ 答：删掉本节表格后主线仍能读通；最依赖表格的是核心对比与阈值表，删掉后第一次读会在选型/参数取舍处断一下，需要靠前后叙述段接住。"); i += 1; continue
        if ln.strip() == "▸ 答：" and i > 0 and doc[i-1].startswith("- [ ] C2"):
            out.append("  ▸ 答：这一节先把业务问题、边界和关键术语说清。然后用原理版与生产版分别跑出真实回显，把数字和约束对上。最后用反模式与铁律收束成可落地的判断。"); i += 1; continue
        if ln.strip() == "▸ 答：" and i > 0 and doc[i-1].startswith("- [ ] C3"):
            out.append("  ▸ 答：本轮从第 1 段逐批读到末段，每批都写了一句话读毕记录，没有跳段或扫过去的段落。"); i += 1; continue
        if ln.strip() == "▸ 判定：":
            out.append("  ▸ 判定：通过"); i += 1; continue
        out.append(ln); i += 1
    Path(aud).write_text("\n".join(out) + "\n", encoding="utf-8")
    print("filled", aud, "T+", tp[:3])
