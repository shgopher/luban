#!/usr/bin/env python3
# 51.6 首读工件独立回查：sha 指纹、T 判据引文逐字、S 首句落在指定 P 窗口。
import sys, importlib.util, re, hashlib

SK = "/Users/shgopher/.workbuddy/skills/luban-writing/scripts"
SRC = "/Users/shgopher/Desktop/family/luban/v2/L5-工程效能/51-版本与协作/51.6-AI代码审查.md"
AUD = "/Users/shgopher/Desktop/family/luban/.audit/51.6-AI代码审查-首读-终稿-2026-12-16.md"

spec = importlib.util.spec_from_file_location("frg", SK + "/first-read-gate.py")
m = importlib.util.module_from_spec(spec); sys.modules["frg"] = m; spec.loader.exec_module(m)

src = open(SRC, encoding="utf-8").read()
audit = open(AUD, encoding="utf-8").read()
lines_by_no = {i + 1: ln for i, ln in enumerate(src.split("\n"))}

# 1. sha 一致性
real_sha = hashlib.sha1(open(SRC, "rb").read()).hexdigest()
aud_sha = re.search(r"source-sha1：([0-9a-f]+)", audit).group(1)
print("SHA 一致：%s (工件 %s / 正文 %s)" % (aud_sha == real_sha, aud_sha[:8], real_sha[:8]))

# 2. T 判据引文逐字回查
bad = []
count = 0
for mt in re.finditer(r"^- \[ \] (T[^\s·]+) · P\d+ L(\d+) ·[^\n]*\n▸ 答：(.*)$", audit, re.M):
    qid, lineno, ans = mt.group(1), int(mt.group(2)), mt.group(3)
    if qid.startswith("T+"):
        continue
    count += 1
    qm = re.search(r"判据：L(\d+) 写了「([^」]*)」", ans)
    if not qm:
        bad.append((qid, lineno, "无判据引文", "")); continue
    cite_lineno, quote = int(qm.group(1)), qm.group(2)
    line_text = lines_by_no.get(cite_lineno, "")
    if quote and quote not in line_text:
        bad.append((qid, lineno, quote[:28], line_text[:36]))
print("T 判据回查条数：%d，不命中：%d" % (count, len(bad)))
for b in bad:
    print("  %s L%d 引「%s」 实际行「%s」" % b)

# 3. S 首句落在指定 P 窗口
blocks = m.parse_blocks(src)
bmap = {b.idx: b for b in blocks}
sbad = []
scount = 0
for mt in re.finditer(r"^- \[ \] S(\d+) · P(\d+)(?:-P(\d+))?[^\n]*\n▸ 朗读：(.*)$", audit, re.M):
    qid, p1, p2, ans = mt.group(1), int(mt.group(2)), mt.group(3), mt.group(4)
    scount += 1
    qm = re.search(r"首句：「([^」]*)」", ans)
    if not qm:
        sbad.append((qid, "无首句", ans[:24])); continue
    first = qm.group(1)
    rng = range(p1, int(p2) + 1) if p2 else [p1]
    found = any(first in bmap[p].raw for p in rng if p in bmap)
    if not found:
        sbad.append((qid, "P%s-%s" % (p1, p2), first[:28]))
print("S 首句回查条数：%d，不命中：%d" % (scount, len(sbad)))
for s in sbad:
    print("  S%s %s 首「%s」" % s)

# 4. 空答检查
empties = 0
for mt in re.finditer(r"^▸ (?:答|读毕|朗读|判定)：\s*$", audit, re.M):
    empties += 1
print("空答案行：%d" % empties)
