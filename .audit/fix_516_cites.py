#!/usr/bin/env python3
# 修正 51.6 工件里 10 条判据行号：题目行号是标题行，判据引文来自其下正文行。
import re
AUD = "/Users/shgopher/Desktop/family/luban/.audit/51.6-AI代码审查-首读-终稿-2026-12-16.md"

# qid -> 正确行号（引文所在正文行）
FIX = {
    "T2": 31, "T3": 65, "T4": 96,
    "T6": 21, "T7": 19, "T8": 29,
    "T24": 102, "T27": 175, "T28": 175, "T51": 271,
}

lines = open(AUD, encoding="utf-8").read().split("\n")
cur = None
out = []
fixed = []
for ln in lines:
    m = re.match(r"^- \[ \] (T\d+) ·", ln)
    if m:
        cur = m.group(1)
    if ln.startswith("▸ 答：") and cur in FIX:
        ans = ln[len("▸ 答："):]
        ans2 = re.sub(r"判据：L\d+ 写了", "判据：L%d 写了" % FIX[cur], ans)
        out.append("▸ 答：" + ans2)
        fixed.append((cur, FIX[cur]))
        cur = None
        continue
    out.append(ln)
open(AUD, "w", encoding="utf-8").write("\n".join(out))
print("修正 %d 条：" % len(fixed), fixed)
