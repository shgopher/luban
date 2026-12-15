#!/usr/bin/env python3
"""填充 10.8 改造前首读工件：只写答案，不改题目。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
AUDIT = ROOT / ".audit/10.8-对象存储系统设计-首读-改造前-2026-12-14.md"
ARTICLE = ROOT / "v2/L0-运行时底座/10-存储基础设施/10.8-对象存储系统设计.md"

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

R0 = (
    "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），"
    "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
)

BATCH = {
    "B1": "标题与一句话先给结论：元数据与数据分开、桶加扁平 key 路由；随后立刻进三层架构表，没有交代读者要会什么。",
    "B2": "一次 PUT 用编号清单讲五步，末句强调先写数据后提交元数据，但清单里 ETag、multipart、chunk 都没铺垫。",
    "B3": "一致性用一张表列新建、覆盖、删除、list、跨区复制的保证，随后一句 S3 时间线，RPO 首现无解释。",
    "B4": "纠删码与三副本并列成表，给出空间开销与修复代价，末句说热副本冷 EC，但 EC、读放大、重建都未定义。",
    "B5": "小文件与 list 用三行表给现象和对策，落到数字又是一张量级表加两条未经验证的云命令。",
    "B6": "反模式两列表、三条铁律、六道自检，末尾关联块里还夹了一条重复的下游行，收尾没有解释如何选型。",
}

question_lines = AUDIT.read_text(encoding="utf-8").splitlines()
T = {}
for line in question_lines:
    m = re.match(r"- \[ \] (T\d+) · P(\d+) L(\d+) · ([^·]+)「([^」]+)」", line)
    if m:
        qid, pno, lno, kind, term = m.groups()
        T[qid] = (
            f"卡点：L{lno} 首现的「{term.strip()}」只出现在表格/清单/结论里，"
            f"没给「一句人话定义 + 一个最小例子 + 它不是什么」；"
            f"补法：在首次出现处补台阶并给可跑例子；"
            f"复核：L{lno} 原稿仍未补（改造前基线）。"
        )

TP = {
    "T+1": "卡点：小写英文「multipart」在 L31 首现，没解释它是一次上传拆成多片的机制；补法：首现给定义与最小命令；复核：L31 原稿仍未补（改造前基线）。",
    "T+2": "卡点：中文生造词「读放大」在 L58 首现，没给手算；补法：用 1 块坏读 4 块的数字逐步算给读者；复核：L58 原稿仍未补（改造前基线）。",
    "T+3": "卡点：小写英文「chunk」在 L23 首现，没解释它是切分后的定长数据块；补法：首现给定义、尺寸例子和它与对象的区别；复核：L23 原稿仍未补（改造前基线）。",
    "T+4": "卡点：词表外动作「重建」在 L55 首现，没给三步手算；补法：补「坏块→读 k 块→算校验→写回」时间线；复核：L55 原稿仍未补（改造前基线）。",
}

S = {}
blocks = frg.parse_blocks(ARTICLE.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}
for line in question_lines:
    m = re.match(r"- \[ \] (S\d+) · P(\d+)(?:-P(\d+))?", line)
    if not m:
        continue
    qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
    win = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx]
    first = win[0].raw.strip().splitlines()[0].strip()
    quote = first[:34]
    S[qid] = f"有叙述（首句：「{quote}」）"

C = {
    "C1": (
        "删表测试：删掉 L17 三层架构表、L40 一致性表、L52 纠删码表、L62 小文件表、"
        "L70 数字表和 L85 反模式表后，只剩六句孤立结论，L36 的先数据后元数据没有前文铺垫，"
        "L58 的读放大、L66 的覆盖写对策断在半空——正文讲不通，表在替正文干活。"
    ),
    "C2": (
        "费曼三句：第一，对象存储把名字和字节分开管，桶加扁平 key 定位对象，所以能横向扩。"
        "第二，写对象要先落数据再提交元数据，这样最坏只是对象暂时不可见，不会读到空洞。"
        "第三，对象不可变，改就写新版本；list 不是查询，业务查询要另建索引。"
    ),
    "C3": (
        "首读复跑：本轮从 P1 读到 P43，逐批留了一句话；最费劲的是 P6-P19，"
        "四张表连着甩出 ETag、chunk、RPO、EC、QPS、multipart，读者在这里掉队，后面全靠猜。"
    ),
}

V = (
    "打回：第一屏没有人、没有场景和麻烦；术语零欠账不成立（ETag/RPO/EC/QPS/chunk/multipart/读放大等首现无台阶）；"
    "三层架构、一致性、纠删码、小文件全是表格开头，删表后正文读不通；"
    "只有一条未验证的 curl 命令，没有原理版和生产版，缺真实输出与失败路径；"
    "反模式只有两列；关联块位置错乱且重复。"
)

answers = {"R0": R0, **BATCH, **T, **TP, **S, **C, "V": V}
out = []
current = None
for line in question_lines:
    qm = re.match(r"^\s*- \[ \] ([A-Za-z0-9+]+)\s*·", line)
    if qm:
        current = qm.group(1)
    am = re.match(r"^(\s*▸\s*(?:答|读毕|朗读|判定)[:：]\s*)", line)
    if am and current in answers:
        line = am.group(1) + answers[current]
    out.append(line)
AUDIT.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"已填 {len(answers)} 条答案（T {len(T)} / S {len(S)} / B {len(BATCH)}）")
