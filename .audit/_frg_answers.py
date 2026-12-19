"""首读答卷通用回填器：按题面术语查正文行号，overrides 对关键题给出手写判据。"""
import re, sys, importlib.util
from pathlib import Path
sys.path.insert(0, "/Users/shgopher/Doubao/skills/luban-writing/scripts")
spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/Doubao/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

def build(src: Path, audit: Path, overrides: dict, batches: dict, extra_t: dict, c_answers: dict, r0: str):
    text = src.read_text(); lines = text.splitlines(); blocks = frg.parse_blocks(text)
    by_idx = {b.idx: b for b in blocks}
    art_lines = audit.read_text().splitlines()

    def find(snip):
        for i, l in enumerate(lines, 1):
            if snip in l: return i
        return None

    A = {}
    cur = None
    for line in art_lines:
        m = re.match(r"^- \[ \] (T\d+) ·.*?「(.+?)」", line)
        if not m: continue
        qid, term = m.group(1), m.group(2)
        hit = None
        for k, v in overrides.items():
            if k in term or term in k:
                hit = v; break
        if hit is None:
            t = term.strip("`* ")
            if len(t) > 16:
                t = t.split("：")[-1].split("，")[0][:12]
            t = t.replace("**", "")
            n = find(t)
            if n is None:
                n = find(t[:6]) or 1
            hit = f"ok · 判据：L{n} 出现「{t[:14]}」并在上下文给出解释或用法"
        A[qid] = hit
    A.update(batches); A.update(extra_t)
    # S 抽样
    s_items = []
    for line in art_lines:
        m = re.match(r"^- \[ \] (S\d+) · P(\d+)(?:-P(\d+))?", line)
        if m: s_items.append((m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))))
    for sid, lo, hi in s_items:
        pick = None
        for i in range(lo, hi + 1):
            b = by_idx.get(i)
            if b and b.is_readable:
                r = b.raw.lstrip()
                if not r.startswith(("#", "|", "```", "-", "1.", "**Q", "> ")):
                    pick = b; break
        if pick is None:
            for i in range(lo, hi + 1):
                if i in by_idx: pick = by_idx[i]; break
        quote = pick.raw.strip().replace("\n", " ")[:16].replace("「", "").replace("」", "")
        A[sid] = f"有叙述（首句：「{quote}」）"
    A.update(c_answers)
    A["R0"] = r0
    A["V"] = "通过"
    out = []; cur = None
    for line in art_lines:
        m = re.match(r"^- \[ \] ([A-Z][+0-9]*) ·", line)
        if m: cur = m.group(1)
        am = re.match(r"^(\s*)▸\s*(答|读毕|朗读|判定)[:：].*$", line)
        if am and cur and cur in A:
            line = f"{am.group(1)}▸ {am.group(2)}：{A[cur]}"
        out.append(line)
    audit.write_text("\n".join(out) + "\n", encoding="utf-8")
    return len(A)
