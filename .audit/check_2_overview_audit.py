#!/usr/bin/env python3
# 独立回查：核对工件每条 T/T+ 判据引文在所指行的窗口是否字面命中，S 首句在指定窗口是否命中。
import re, sys, importlib.util, difflib
from pathlib import Path

SKILL="/Users/shgopher/.workbuddy/skills/luban-writing"
SPEC="/Users/shgopher/Desktop/family/luban/v2/需求/2-业务与领域建模/0-概论.md"
AUDIT="/Users/shgopher/Desktop/family/luban/.audit/0-概论-首读-2026-12-16.md"

spec=importlib.util.spec_from_file_location("frg",SKILL+"/scripts/first-read-gate.py")
m=importlib.util.module_from_spec(spec); sys.modules["frg"]=m; spec.loader.exec_module(m)

text=Path(SPEC).read_text(); lines=text.splitlines()
src,questions,answers,fields=m.parse_audit(Path(AUDIT))
print("工件sha == 正文sha：", src==m.sha1_text(text), f"({src[:10]})")

def norm(s): return re.sub(r"[\s`*#>|_—–\-·、，。：；！？「」\"\"''（）()\[\]…]","",s)

tmis=[]; tcheck=0
for qid,a in answers.items():
    if not qid.startswith("T") or m.is_empty_answer(a): continue
    if re.search(r"卡点|未解释|没解释|看不懂",a): continue
    mm=re.search(r"L(\d+)",a)
    if not mm: continue
    ln=int(mm.group(1))
    quotes=re.findall(r"[「\"]([^」\"]{6,60})[」\"]",a)
    if not quotes: continue
    window="".join(lines[max(0,ln-2):min(len(lines),ln+1)])
    nw=norm(window)
    for q in quotes[:2]:
        tcheck+=1
        nq=norm(q)
        if nq and nq not in nw:
            ratio=difflib.SequenceMatcher(None,nq,nw).find_longest_match(0,len(nq),0,len(nw)).size/len(nq)
            if ratio<0.75: tmis.append((qid,ln,q[:40]))

smis=[]; scheck=0
by={b.idx:b for b in m.parse_blocks(text) if b.is_readable}
for qid,a in answers.items():
    if not qid.startswith("S") or m.is_empty_answer(a): continue
    if re.search(r"全条目|全代码",a): continue
    quote=m.quoted_first_sentence(a)
    q=questions.get(qid,"")
    mm=re.search(r"P(\d+)(?:-P(\d+))?",q)
    if not (quote and mm): continue
    lo=int(mm.group(1)); hi=int(mm.group(2) or lo)
    win=[i for i in range(lo,hi+1) if i in by]
    scheck+=1
    if not any(m.prefix_match(quote,by[i].raw) for i in win):
        smis.append((qid,lo,hi,quote[:30]))

print(f"T/T+ 判据引文回查：核对 {tcheck} 条，mismatch {len(tmis)}")
for x in tmis: print("  T MISMATCH",x)
print(f"S 首句回查：核对 {scheck} 条，mismatch {len(smis)}")
for x in smis: print("  S MISMATCH",x)
print("判定：", answers.get("V",""))
sys.exit(0 if (not tmis and not smis and src==m.sha1_text(text)) else 1)
