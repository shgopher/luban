#!/usr/bin/env python3
"""独立回查：按工件当前题目，逐条核对 ok 判据引文、S 首句是否真实存在。
verify 只查行号存在与格式，本脚本补上「内容真实性」这一层。"""
import re, importlib.util, sys
from pathlib import Path
ROOT = Path("/Users/shgopher/Desktop/family/luban")
lines = (ROOT/"v2/L0-运行时底座/0-概论.md").read_text().splitlines()
audit = (ROOT/".audit/0-概论-首读-2026-12-16.md").read_text().splitlines()

# 1) 判据引文回查：每条 ▸ 答：ok · 判据：Lxx「片段」 检查片段是否在该行
mis_cite=[]
for i,l in enumerate(audit):
    if "▸ 答：ok" not in l and "▸ 答： ok" not in l: continue
    m = re.search(r'判据：L(\d+)\s*「([^」]+)」', l)
    if not m: continue
    ln=int(m.group(1)); frag=m.group(2)
    if ln<1 or ln>len(lines):
        mis_cite.append((i+1,"行号越界",ln,frag)); continue
    if frag not in lines[ln-1]:
        mis_cite.append((i+1,"片段不在该行",ln,frag))
print("判据引文回查：命中", len(mis_cite), "处不一致")

# 2) S 首句回查：用 parse_blocks 还原窗口，检查首句前缀是否在窗口原文中
p=Path.home()/".workbuddy/skills/luban-writing/scripts/first-read-gate.py"
spec=importlib.util.spec_from_file_location("frg",p); frg=importlib.util.module_from_spec(spec)
sys.modules["frg"]=frg; spec.loader.exec_module(frg)
blocks=frg.parse_blocks("\n".join(lines))
def window(spec):
    m=re.match(r'P(\d+)(?:-P?(\d+))?',spec)
    a=int(m.group(1)); b=int(m.group(2) or m.group(1))
    return "\n".join(bl.raw for bl in blocks if a<=bl.idx<=b)
mis_s=[]
snum=0
for i,l in enumerate(audit):
    m=re.match(r'- \[ \] S(\d+) · (P[\d-]+(?:-P?\d+)?)',l)
    if not m: continue
    snum+=1
    wspec=m.group(2)
    # 下一行是朗读答案
    nxt=audit[i+1] if i+1<len(audit) else ""
    sm=re.search(r'首句：「([^」]+)」',nxt)
    if not sm:
        mis_s.append((snum,wspec,"无首句",nxt[:40])); continue
    first=sm.group(1)
    w=window(wspec)
    if first not in w:
        mis_s.append((snum,wspec,"首句不在窗口",first[:40]))
print("S 首句回查：题数", snum, "命中", len(mis_s), "处不一致")
for x in mis_cite[:20]: print("  CITE", x)
for x in mis_s[:20]: print("  S", x)
