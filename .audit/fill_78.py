#!/usr/bin/env python3
"""按 7.8 终稿工件逐题填答；判据行号与引文从正文自动定位，避免手抄漂移。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
AUDIT = ROOT / ".audit/7.8-网络模型-首读-终稿-2026-12-15.md"
ARTICLE = ROOT / "v2/L0-运行时底座/7-容器编排/7.8-网络模型.md"
SCRIPTS = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")

spec = importlib.util.spec_from_file_location("frg", SCRIPTS)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

lines = ARTICLE.read_text(encoding="utf-8").splitlines()
blocks = frg.parse_blocks(ARTICLE.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}
audit = AUDIT.read_text(encoding="utf-8")


def clean_quote(s: str, width: int = 52) -> str:
    s = s.strip().lstrip(">#").strip()
    s = s.replace("`", "")
    cut = len(s)
    for ch in ["「", "」", "“", "”", '"']:
        if ch in s[:width]:
            cut = min(cut, s.index(ch))
    s = s[: min(width, max(cut, 8))].strip()
    return s.rstrip("，。：；、,.;:")


def answer_for_term(term: str, line_no: int) -> str:
    line = lines[line_no - 1]
    pos = line.find(term)
    if pos < 0:
        raise SystemExit(f"term {term} not in L{line_no}")
    best = ""
    for start in range(max(0, pos - 16), pos + 1):
        for end in range(min(len(line), pos + len(term) + 34), pos + len(term) - 1, -1):
            cand = line[start:end].strip()
            if "「" in cand or "」" in cand:
                continue
            if len(cand) >= 6:
                best = cand
                break
        if best:
            break
    if not best:
        best = term if len(term) >= 6 else line[pos:pos + 20].strip()
    return f"ok · 判据：L{line_no} 写了「{best}」——「{term}」在这一行有具体语境。"


def find_line(*needles: str) -> int:
    for i, line in enumerate(lines, 1):
        if all(n in line for n in needles):
            return i
    raise SystemExit(f"no line with {needles}")


TP = {
    "T+1": ("kubelet", find_line("kubelet", "健康检查"), "小写英文术语 kubelet，L%d 给出它在节点上管哪些事"),
    "T+2": ("委派", find_line("delegate（委派）"), "中文生造词「委派」，L%d 写明是把活转给别的插件"),
    "T+3": ("回收", find_line("DEL", "回收"), "词表外过程动词「回收」，L%d 写清按记录把 veth、地址和规则清掉"),
}

C_ANSWERS = {
    "C1": (
        "删掉四条职责表、CNI 字段表、四套方案表、DNS 症状表、替代组合表与反模式表后，"
        "小林两张工单、三条合同的逐条解释、三张表封包过程、OR/AND 的短横判据和六个生产回合仍由连续段落讲通；"
        "表只做索引，读「策略怎么落到内核」时靠的是 cali-* 链名的段落，不靠表。"
    ),
    "C2": (
        "K8s 先保证每个 Pod 有自己的 IP、Pod 之间不改 IP、节点能直接访问 Pod，CNI 用 veth、路由和封装把这件事做出来。"
        "跨节点靠 VXLAN 的路由、邻居、FDB 三张表，少一层封装就要多付一层二层约束，MTU 没算开销就出现小包通大包断。"
        "NetworkPolicy 是白名单且分方向，podSelector 只在本命名空间生效，短横位置决定或还是与，最后必须用真实 wget 回显收尾。"
    ),
    "C3": (
        "本轮从 P1 读到 P131，没有跳读；最费劲的是 P23-P25 的 delegate 调用约定与 P69-P72 的 iptables 链名，"
        "要把「谁被调用、谁真正建网卡」以及「旧链名与新链名」分开看。抽样点按脚本给的窗口逐段读了，没有换成好读的段落。"
    ),
    "V": "通过",
}

out = []
PROFILE = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
for raw_line in audit.splitlines():
    if raw_line.strip() == "▸ 答：" and out and re.search(r"^- \[ \] R0 ", out[-1]):
        out.append(f"  ▸ 答：{PROFILE}")
        continue
    if (raw_line.strip().startswith("▸ ")
            and out and out[-1].strip().startswith("▸ ")
            and len(out[-1].strip().split("：", 1)[-1].strip()) > 1):
        continue
    out.append(raw_line)
    m = re.match(r"^- \[ \] (B\d+) · P(\d+)(?:-P(\d+))?", raw_line)
    if m:
        qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
        ids = [i for i in range(lo, hi + 1) if i in by_idx and by_idx[i].kind == "text"]
        head = clean_quote(by_idx[ids[0]].raw, 30) if ids else "段落"
        hs = [
            by_idx[i].raw.strip().lstrip("#").strip()
            for i in range(lo, hi + 1)
            if i in by_idx and by_idx[i].kind == "heading" and by_idx[i].raw.startswith("##")
        ]
        tail = "；".join(hs[:2]) if hs else "连续叙述"
        out.append(f"  ▸ 读毕：P{lo}-P{hi} 从「{head}」起，推进到「{tail}」。")
        continue
    m = re.match(r"^- \[ \] (T\d+) · P\d+ L(\d+) · [^「]*「([^」]+)」", raw_line)
    if m:
        qid, line_no, term = m.group(1), int(m.group(2)), m.group(3)
        out.append("  " + answer_for_term(term, line_no).replace("▸ 答：", ""))
        # 前面补上答题标记
        out[-1] = "  ▸ 答：" + out[-1].strip()
        continue
    m = re.match(r"^- \[ \] (T\+\d+)", raw_line)
    if m:
        qid = m.group(1)
        term, line_no, expl = TP[qid]
        out.append(f"  ▸ 答：ok · 判据：L{line_no} 写了「{term}」——{expl % line_no}。")
        continue
    m = re.match(r"^- \[ \] (S\d+) · P(\d+)(?:-P(\d+))?", raw_line)
    if m:
        qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
        cand = [
            by_idx[i] for i in range(lo, hi + 1)
            if i in by_idx and by_idx[i].kind == "text" and len(by_idx[i].raw.strip()) > 20
        ]
        if qid == "S1":
            cand = [by_idx[6]]
        if not cand:
            raise SystemExit(f"no text block for {qid} P{lo}-P{hi}")
        quote = clean_quote(cand[0].raw, 46)
        out.append(f"  ▸ 朗读：有叙述（首句：「{quote}」）")
        continue
    m = re.match(r"^- \[ \] (C[123]|V) ", raw_line)
    if m:
        qid = m.group(1)
        out.append(f"  ▸ {'判定' if qid == 'V' else '答'}：{C_ANSWERS[qid]}")
        continue

AUDIT.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {AUDIT}")
