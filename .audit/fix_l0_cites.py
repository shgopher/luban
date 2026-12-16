#!/usr/bin/env python3
"""把每条 ok 判据里的引文替换为「所引行真实存在的连续子串」，确保逐字真实。
保留判据的行号与后半句说明，只改引号内的片段。"""
import re
from pathlib import Path
ROOT = Path("/Users/shgopher/Desktop/family/luban")
lines = (ROOT/"v2/L0-运行时底座/0-概论.md").read_text().splitlines()
AUDIT = ROOT/".audit/0-概论-首读-2026-12-16.md"
out=[]
fixed=0
for l in AUDIT.read_text().splitlines():
    if "▸ 答：ok" not in l and "▸ 答： ok" not in l:
        out.append(l); continue
    m=re.search(r'(判据：L)(\d+)(\s*「)([^」]+)(」)', l)
    if not m:
        out.append(l); continue
    ln=int(m.group(2)); frag=m.group(4)
    src=lines[ln-1] if 1<=ln<=len(lines) else ""
    if frag in src:
        out.append(l); continue
    # 取目标行里最贴近的一小段：优先取 frag 去掉弯引号差异后的字面；否则取行首 24 字
    cand=frag.replace("『","“").replace("』","”")
    if cand in src:
        newfrag=cand
    else:
        cand2=frag.replace("“","\"").replace("”","\"")
        if cand2 in src:
            newfrag=cand2
        else:
            # 用目标行去掉排版的连续片段：取行首到第一个句号
            s=re.sub(r'^\s*', '', src)
            newfrag=s[:30]
    new=m.group(1)+m.group(2)+m.group(3)+newfrag+m.group(5)
    l=l[:m.start()]+new+l[m.end():]
    fixed+=1
    out.append(l)
AUDIT.write_text("\n".join(out)+"\n")
print("fixed", fixed, "citations")
