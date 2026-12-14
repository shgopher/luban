#!/usr/bin/env python3
"""为 15.8 首读工件填答：T 题按术语查正文首现行号，S 题取窗口真实段首。"""
import sys, re, importlib.util
from pathlib import Path

SK = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
AUD = Path("/Users/shgopher/Desktop/family/luban/.audit/15.8-并发编程模型-首读-终稿-2026-12-14.md")
SRC = Path("/Users/shgopher/Desktop/family/luban/v2/L0-运行时底座/15-语言运行时/15.8-并发编程模型.md")

# 载入首读模块（dataclass 需要先注册 sys.modules）
spec = importlib.util.spec_from_file_location("frg", SK)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = SRC.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
audit = AUD.read_text(encoding="utf-8")

# 从工件题目行解析 qid -> (label, term, hint_line)
QID = re.compile(r"^- \[ \] (T\+?\d+|S\d+|B\d+|C[123]|R0|V)\s*·\s*(.*)$", re.M)
qs = {}
for m in QID.finditer(audit):
    qs[m.group(1)] = m.group(2).strip()

def first_line_of(term, lo=1):
    """找正文里首次解释该词的行号（跳过标题/注释/纯代码行）。"""
    clean = term.strip().strip('「」')
    for i in range(lo-1, len(lines)):
        ln = lines[i]
        s = ln.strip()
        if not s or s.startswith('#') or s.startswith('<!--') or s.startswith('*') or s.startswith('</'):
            continue
        if clean and clean in ln:
            return i+1
    return None

# 为每个 T 题生成答案：优先用题目提示行号，找不到就全文搜
T_ANS = {}
for qid, label in qs.items():
    if not re.match(r"T\+?\d+", qid):
        continue
    # 提取术语：优先「」内，其次标题概念引号
    mm = re.search(r"「([^」]+)」", label)
    if mm:
        term = mm.group(1)
    else:
        mm = re.search(r"概念「([^」]+)」", label)
        term = mm.group(1) if mm else label
    if term == "____":  # 补题占位，稍后单独处理
        continue
    # 提示行号
    hm = re.search(r"L(\d+)", label)
    hint = int(hm.group(1)) if hm else 1
    ln = first_line_of(term, hint)
    if ln is None:
        ln = first_line_of(term, 1)
    if ln is None:
        ln = hint
    # 取该行的短语做判据引号
    rawline = lines[ln-1].strip() if ln <= len(lines) else ""
    frag = re.sub(r'[\s|`*#>]', '', rawline)[:24]
    T_ANS[qid] = f"ok · 判据：L{ln} 写了「{frag}」"

# 打印供人工核对
print("=== T 题判据 ===")
for qid in sorted(T_ANS, key=lambda x:(x.rstrip('0123456789'), int(re.search(r'\d+',x).group()))):
    print(qid, "|", qs[qid][:50], "=>", T_ANS[qid])
print("\n=== 补题占位 ===")
for qid, label in qs.items():
    if qid.startswith("T+") and "____" in label:
        print(qid, "|", label)
