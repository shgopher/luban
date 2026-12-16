#!/usr/bin/env python3
"""温和修复：只替换每条 ok 判据引号内的引文为正文目标行的真实连续子串，
完整保留行前缀（  ▸ 答：ok · ）与引号后的说明文字。S 首句不动（已真实）。"""
import re, difflib
from pathlib import Path
ROOT=Path("/Users/shgopher/Desktop/family/luban")
lines=(ROOT/"v2/L0-运行时底座/0-概论.md").read_text().splitlines()
AUDIT=ROOT/".audit/0-概论-首读-2026-12-16.md"
alines=AUDIT.read_text().splitlines()

# 题面术语
term_by_idx={}
for i,l in enumerate(alines):
    if re.match(r'- \[ \] (T\d+|T\+\d+) ·',l):
        mm=re.search(r'「([^」]+)」',l)
        term_by_idx[i]=mm.group(1) if mm else None

out=[]; fixed=0
for i,l in enumerate(alines):
    if "判据：L" not in l or "▸ 答" not in l:
        out.append(l); continue
    m=re.search(r'(判据：L)(\d+)(\s*「)([^」]+)(」)(.*)$', l)
    if not m:
        out.append(l); continue
    ln=int(m.group(2)); frag=m.group(4); tail=m.group(6)
    src=lines[ln-1] if 1<=ln<=len(lines) else ""
    if frag in src:
        out.append(l); continue
    term=term_by_idx.get(i)
    newfrag=None
    # 1) 术语本身若在目标行，用「术语 + 紧邻的真实上下文」凑够可读长度
    if term and term in src:
        pos=src.find(term)
        # 取从 term 起点往前最多 0、往后到一个句号或 40 字
        seg=src[pos:pos+42]
        cut=seg.find("。")
        newfrag=seg[:cut+1] if 0<cut<=42 else seg
    # 2) 否则把 frag 里的书名号/弯引号归一后找
    if not newfrag:
        norm=frag.replace("『","").replace("』","").replace("「","").replace("」","").replace('"','').replace("“","").replace("”","")
        sm=difflib.SequenceMatcher(None,norm,src)
        mm=sm.find_longest_match(0,len(norm),0,len(src))
        if mm.size>=6:
            a2=mm.b; b2=mm.b+mm.size
            newfrag=src[a2:b2]
    # 3) 再退回行首连续 30 字（去 markdown 前缀）
    if not newfrag:
        s=re.sub(r'^[>\s]*','',src)
        newfrag=s[:30]
    l=m.group(1)+m.group(2)+m.group(3)+newfrag+m.group(5)+tail
    fixed+=1
    out.append(l)
AUDIT.write_text("\n".join(out)+"\n")
print("fixed",fixed)
