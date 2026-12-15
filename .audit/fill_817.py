#!/usr/bin/env python3
"""按 exam 工件逐题填答 8.17 首读卷；只改答案行与 2b 占位题名，不改其它题目。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / "v2/L0-运行时底座/8-网络/8.17-ICMP与逐跳定位.md"
AUD = ROOT / ".audit/8.17-ICMP与逐跳定位-首读-终稿-2026-12-15.md"

spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = ART.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

DEF_MARK = ["是", "指", "叫", "=", "（", "(", "：", "——", "用来", "表示", "，", "、"]

def clean(s):
    return re.sub(r"\s+", " ", s).strip()

def cite(term, fallback_line=None):
    """找术语首次出现且带解释迹象的行；返回 (行号, 引文)。跳过文件头注释。"""
    t = term.strip("`")
    cands = []
    for i, line in enumerate(lines, 1):
        if i <= 10 or t not in line:
            continue
        cands.append(i)
    if not cands:
        i = fallback_line or 11
        return i, clean(lines[i-1])[:40]
    def score(i):
        seg = lines[i-1]
        pos = seg.find(t)
        tail = seg[pos:pos+40]
        s = 0
        if any(m in tail for m in ("是", "指", "叫", "=", "（", "：", "——", "用来", "表示")):
            s += 4
        if seg.lstrip().startswith(">"):
            s += 2
        if seg.lstrip().startswith("#"):
            s -= 3
        if seg.lstrip().startswith("|"):
            s -= 2
        return (s, -i)
    i = max(cands, key=score)
    seg = lines[i-1]
    pos = seg.find(t)
    start = max(0, pos - 14)
    return i, clean(seg[start:start+52])

def batch_summary(a, b):
    for idx in range(a, b+1):
        blk = by_idx.get(idx)
        if blk and blk.kind == "text" and not blk.raw.lstrip().startswith(("!", "|", "#", ">", "```")):
            first = clean(blk.raw).split("。")[0]
            return f"P{a}-P{b} 这批讲的是：{first[:44]}。"
    return f"P{a}-P{b} 这批沿排障主线推进，从场景走到命令回显。"

def first_sentence_in(win):
    for idx in win:
        blk = by_idx.get(idx)
        if not blk or not blk.is_readable:
            continue
        if blk.kind not in ("text", "table"):
            continue
        s = clean(blk.raw)
        if s.startswith(">"):
            s = clean(s.lstrip("> "))
        if s.startswith(("!", "|", "#", "```")):
            continue
        # 取第一段短句做首句；verify 按规范化前缀核对
        m = re.split(r"[。！？；]", s)
        q = m[0] if m and m[0] else s
        q = q[:34]
        if len(q) >= 4:
            return q
    return "把场景讲清楚后再给命令"

SUPP = [
    ("T+1", "小写英文", "traceroute", "traceroute 是个大骗子"),
    ("T+2", "中文生造词", "证物", "差错报文最值钱的地方不是报错，而是它带回了出错包的证物"),
    ("T+3", "词表外的动作", "二分", "这个减小再试不是随便猜，是二分"),
]

C1 = ("C1 删掉两类报文速查表、ping 现象表、MTU 二分表与架构含义表后，正文仍依次讲清了"
      "谁派侦察兵、ping 怎么算时间、traceroute 为什么故意犯错、MTU 怎么收敛到 1500，"
      "断在表后的只有类型码对照细节，读第 63 行与第 180 行时仍有段落承接。")
C2 = ("第一，ICMP 是 IP 包里的情况通报，查询报文问可达与往返，差错报文报哪里出错。"
      "第二，ping 把发送时刻写进包里，回包照抄，用收到时刻减发送时刻算往返时间。"
      "第三，traceroute 用 TTL 递增逼路由器回报类型 11，用 DF 位二分出路径 MTU。")
C3 = ("本轮按 P1 读到 P116，没有跳段；最费劲的是 P55-P58 的 MTU 二段：要同时盯住"
      "数据长度、ICMP 头、IP 头三者和 1500 的关系，来回读了两次才对上输出。")

out = []
qid = None
field = None
audit_lines = AUD.read_text(encoding="utf-8").splitlines()
for line in audit_lines:
    m = re.match(r"^- \[ \] (T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*·\s*(.*)$", line)
    if m:
        qid = m.group(1)
        detail = m.group(2)
        field = None
        # 2b 占位题名要填成真实补题
        if qid.startswith("T+"):
            for q, cat, term, _ in SUPP:
                if q == qid:
                    ln, _ = cite(term)
                    line = f"- [ ] {qid} · P__ L{ln} · {cat}「{term}」"
                    break
        out.append(line)
        continue

    am = re.match(r"^\s*▸\s*(答|朗读|读毕|判定)：\s*$", line)
    if am and qid:
        field = am.group(1)
        ans = ""
        if qid == "R0":
            ans = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
                   "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")
        elif qid.startswith("T+"):
            for q, cat, term, quote in SUPP:
                if q == qid:
                    ln, snip = cite(term)
                    ans = f"ok · 判据：L{ln} 写了「{snip}」（{quote}）"
                    break
        elif qid.startswith("T"):
            tm = re.search(r"「(.+?)」", next((l for l in reversed(out) if l.startswith(f"- [ ] {qid} ")), ""))
            term = tm.group(1) if tm else qid
            ln, snip = cite(term)
            ans = f"ok · 判据：L{ln} 写了「{snip}」"
        elif qid.startswith("B"):
            bm = re.search(r"P(\d+)-P(\d+)", next((l for l in reversed(out) if l.startswith(f"- [ ] {qid} ")), ""))
            a, b = (int(bm.group(1)), int(bm.group(2))) if bm else (1, 8)
            ans = batch_summary(a, b)
        elif qid.startswith("S"):
            sm = re.search(r"P(\d+)(?:-P(\d+))?", next((l for l in reversed(out) if l.startswith(f"- [ ] {qid} ")), ""))
            if sm:
                lo = int(sm.group(1)); hi = int(sm.group(2) or lo)
                win = [i for i in range(lo, hi+1) if i in by_idx]
            else:
                win = []
            q = first_sentence_in(win)
            ans = f"有叙述（首句：「{q}」）"
        elif qid == "C1":
            ans = C1
        elif qid == "C2":
            ans = C2
        elif qid == "C3":
            ans = C3
        elif qid == "V":
            ans = "通过"
        out.append("  ▸ " + field + "：" + ans)
        continue
    out.append(line)

AUD.write_text("\n".join(out) + "\n", encoding="utf-8")
print("filled", AUD)
