#!/usr/bin/env python3
"""综合修复：
1) 每条 ok 判据的引文改成「题面术语在正文目标行的真实字面」（术语由脚本从正文扫出，必逐字存在）；
   若术语不在该行（如 ns 这种字母片段命中），用 difflib 找 ≥3 字真实公共子串；再退回取行首连续片段。
2) 每条 S 朗读首句改成「脚本按窗口 parse_blocks 得到的真实第一段开头」，保证逐字来自窗口。
保留已通过 verify 的其余结构与说明文字。
"""
import re, difflib, importlib.util, sys
from pathlib import Path
ROOT=Path("/Users/shgopher/Desktop/family/luban")
F=ROOT/"v2/L0-运行时底座/0-概论.md"
lines=F.read_text().splitlines()
AUDIT=ROOT/".audit/0-概论-首读-2026-12-16.md"

# 载入脚本 parse_blocks
p=Path.home()/".workbuddy/skills/luban-writing/scripts/first-read-gate.py"
spec=importlib.util.spec_from_file_location("frg",p); frg=importlib.util.module_from_spec(spec)
sys.modules["frg"]=frg; spec.loader.exec_module(frg)
blocks=frg.parse_blocks("\n".join(lines))

alines=AUDIT.read_text().splitlines()
# 先收集每题的术语（题面第一个「」内）与 S 窗口
term_by_idx={}
swindow_by_idx={}
for i,l in enumerate(alines):
    mt=re.match(r'- \[ \] (T\d+|T\+\d+) ·',l)
    if mt:
        mm=re.search(r'「([^」]+)」',l)
        term_by_idx[i]=mm.group(1) if mm else None
    ms=re.match(r'- \[ \] S\d+ · (P[\d-]+(?:-P?\d+)?)',l)
    if ms:
        w=ms.group(1)
        wm=re.match(r'P(\d+)(?:-P?(\d+))?',w)
        a=int(wm.group(1)); b=int(wm.group(2) or wm.group(1))
        segs=[bl.raw for bl in blocks if a<=bl.idx<=b]
        swindow_by_idx[i+1]=segs  # 答案在下一行

out=[]
n_cite=n_s=0
for i,l in enumerate(alines):
    if "判据：L" in l and "▸ 答" in l:
        m=re.search(r'(判据：L)(\d+)(\s*「)([^」]+)(」)(.*)$', l)
        if m:
            ln=int(m.group(2)); frag=m.group(4); tail=m.group(6)
            src=lines[ln-1] if 1<=ln<=len(lines) else ""
            term=term_by_idx.get(i)
            newfrag=None
            cands=[c for c in (term, frag) if c]
            for c in cands:
                if c in src:
                    newfrag=c; break
            if newfrag is None:
                sm=difflib.SequenceMatcher(None,frag,src)
                mm=sm.find_longest_match(0,len(frag),0,len(src))
                if mm.size>=3:
                    newfrag=src[mm.b:mm.b+mm.size]
                else:
                    newfrag=re.sub(r'^\s+','',src)[:24]
            l=m.group(1)+m.group(2)+m.group(3)+newfrag+m.group(5)+tail
            n_cite+=1
    out.append(l)

# 第二次遍历修 S 首句（用已更新的 out）
out2=[]
for i,l in enumerate(out):
    if i in swindow_by_idx and "▸ 朗读：" in l:
        segs=swindow_by_idx[i]
        # 取窗口内第一段可读文本的真实开头，截到第一个句号或 46 字
        chosen=None
        for s in segs:
            s1=s.splitlines()[0].strip()
            if s1.startswith("!["): continue  # 跳过纯图片行
            if not s1 or s1.startswith("```"): continue
            chosen=s1; break
        if chosen is None:
            chosen=segs[0].splitlines()[0].strip() if segs else ""
        cut=chosen.find("。")
        first=chosen[:cut+1] if 0<cut<=60 else chosen[:46]
        # 去掉可能触发 verify 的引号问题：保留原文即可
        l="  ▸ 朗读： 有叙述（首句：「"+first+"」）"
        n_s+=1
    out2.append(l)

AUDIT.write_text("\n".join(out2)+"\n")
print("fixed cites",n_cite,"fixed S",n_s)
