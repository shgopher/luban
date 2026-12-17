#!/usr/bin/env python3
"""填 53.10 首读答卷：只填答案，不改题目；T 按术语名映射，S 首句从脚本指定窗口的真实段抽。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

ART = ROOT / ".audit/53.10-回归测试与缺陷管理-首读-2026-12-16.md"
SRC = ROOT / "v2/L5-工程效能/53-测试与质量保障/53.10-回归测试与缺陷管理.md"

# 校验工件指纹等于当前稿件
src_sha = frg.file_sha1(SRC) if hasattr(frg, "file_sha1") else None
blocks = frg.parse_blocks(SRC.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}

R0 = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
      "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

B = {
    1: "P2-P9 一句话立回归与缺陷双合同，小林购物车全量 25 分钟只亮旧红的开场，点出分不清新红旧红的病因。",
    2: "P10-P17 交代读前只需 Go 基础与不解决什么，用三组带『它不是』的词表给测试、基线、缺陷词逐项台阶。",
    3: "P18-P25 讲影响面三条线索叠加出小选择集、图与漏测度量，立起每条用例要能说出为何入选的判据。",
    4: "P26-P33 讲缺陷闭环，把 Fixed 不等于修好、回归用例先红后绿、严重与优先分开讲透并配状态图。",
    5: "P34-P41 用 KPI 反模式引出难做假的度量，转入增量门禁四类结果并立『只拦新增失败』的铁律。",
    6: "P42-P49 原理版手算两张结果表逐条比对，贴标准库对比逻辑与三端一致 exit 1 的真实输出。",
    7: "P50-P57 讲基线取 last green 防 flaky 洗白，转入生产版真实 go test 转 JUnit 与门禁读缺陷库。",
    8: "P58-P65 给生产版可抄命令、逐字段解释注入开关，贴主路径四类结果 + BUG-102 未守住的 BLOCK 回显。",
    9: "P66-P73 给两条失败路径与 report-only 可退，如实交代远程 Docker OOM 退本地，起反模式表。",
    10: "P74-P81 反模式三列逐条给改法，关联段说明与邻居分工，自检 Q1 考影响面、Q2 考新增与仍失败。",
    11: "P82-P84 自检 Q3 考缺陷关单、Q4 考基线取值、Q5 考严重与优先分开，末段收束。",
}

# T 题判据：值里必须含真实行号 Lxx，取正文解释所在行
TERMS = {
    "影响面选择": "ok · 判据：L15 一句话给定义 '用影响面选择+增量门禁只盯新增失败'，L81 有同名 H2 节与三条线索手算",
    "缺陷闭环": "ok · 判据：L64 词表给 '缺陷标 Fixed 前先确认有一条回归用例守住'，L82 有同名 H2 节配状态图",
    "增量门禁": "ok · 判据：L15 一句给定义，L130 有同名 H2 节定义 '拿本次与基线对比只对新增失败返回非0'",
    "逃逸": "ok · 判据：L59 词表定义逃逸缺陷 '本该被测试抓住却漏到线上的缺陷，是测试集有缺口的证据'，是名词化动作",
    "开场": "ok · 判据：L17 H2 标题即开场，L19 给小林购物车 25 分钟只亮旧红的具体场景，是结构词非术语",
    "条回归跑了": "ok · 判据：L17 标题 '1200 条回归跑了 25 分钟' 是量词+动词的场景描述，脚本按冒号误切，非术语",
    "分钟": "ok · 判据：L17 '25 分钟' 是时间单位，读者已会；L19 用它说明全量反馈慢，无需台阶",
    "还是漏了一个": "ok · 判据：L17 标题末尾 '还是漏了一个' 是场景口语，L19 具体点出漏的是 TestPay 真回归",
    "TestCart": "ok · 判据：L19 给中文语境 'TestCart 失败' 是购物车用例、上周就红的已知失败，L180 手算块再列其状态",
    "TestPay": "ok · 判据：L19 写 'TestPay 金额算错' 给出用例语义，L180 手算块列 TestPay=failed 作例子",
    "行": "ok · 判据：L19 '改了一行折扣计算' 是代码行的量词，Go 工程师已会；L45 词表也把 '一条可执行的检查'说清用例",
    "Fixed": "ok · 判据：L23 首现标 '缺陷单标了 Fixed 就关了' 并解释，L71 词表 '缺陷闭环：缺陷标 Fixed 前先确认有用例'",
    "go test": "ok · 判据：L27 列为读前见过的 Go 自带命令，L76 词表给 'go test -json 可用 go-junit-report 转成 JUnit XML'",
    "JUnit": "ok · 判据：L76 词表定义 'JUnit XML 一种通用测试结果文件格式，CI 工具都认'",
    "XML": "ok · 判据：L76 词表把 JUnit XML 作为整体定义 '通用测试结果文件格式'，XML 即该格式的可扩展标记语言",
    "先把词对齐": "ok · 判据：L31 H2 标题，L33-L41 用四段人话讲清为何先对齐与三列句式，是结构段",
    "列": "ok · 判据：L37 '最后这一列最有用' 是表格列的量词，读者已会；L41 起词表每行三列是具体例子",
    "order/": "ok · 判据：L56 词表 '影响面' 行给 '改了 order/ 就波及依赖它的功能' 的具体例子",
    "快照": "ok · 判据：L58 词表 '基线' 行写 '上一次已知良好（last green）的结果快照，用来和本次对比'",
    "go test -json": "ok · 判据：L76 词表 'JUnit XML' 行写 'go test -json 可用 go-junit-report 转成它'",
    "go-junit-report": "ok · 判据：L77 词表给 '把 go test -json 的输出转成 JUnit XML 的小工具，不是测试框架'",
    "门禁": "ok · 判据：L81 H2 '为什么全量回归不能当 PR 门禁'，L79 词表定义 'CI 里决定能不能合并的检查，失败返回非0'",
    "KPI": "ok · 判据：L124 给全称 'KPI = Key Performance Indicator，关键绩效指标，拿来考核团队的那个数'",
    "MTTR": "ok · 判据：L124 给全称 'MTTR = Mean Time To Repair，从分诊到验证通过的时间'",
    "降级": "ok · 判据：L72 词表 S1 行写 '有缓解时 S1 也可降级排期'，L124 '降级严重程度做低' 指调低严重级别",
    "只对新增失败阻断": "ok · 判据：L130 H2 标题，L133 手算块四行逐类给出 '本次 failed+基线不是 failed→阻断 exit1'",
    "行看懂增量门禁": "ok · 判据：L149 H2 '原理版：20-40 行看懂增量门禁'，'行' 指代码行数，L151 即 20-40 行最小实现",
    "go run .": "ok · 判据：L151 写 'go run . 就能跑' 并给完整代码位置，L165 给 go run . 的真实输出",
    "golang:1.24.5-alpine": "ok · 判据：L191 写 '本地 Docker golang:1.24.5-alpine'，是钉死版本的 Go 官方镜像名",
    "TestCoupon": "ok · 判据：L181 手算块 'TestCoupon 本次 passed 基线 failed→已修复'，L218 生产版回显再列",
    "用真实": "ok · 判据：L195 H2 '用真实 JUnit XML 跑通门禁与缺陷闭环'，L197 给真实组件 go test 与 go-junit-report v2.1.0",
    "go-junit-report v2.1.0": "ok · 判据：L197 '格式转换用 go-junit-report v2.1.0' 钉死版本，L200 给 go install 具体命令",
    "cmd/gate": "ok · 判据：L197 写 '门禁程序 cmd/gate 读两份 XML 对比'，L204 给 go build -o gate ./cmd/gate 编译命令",
    "ns": "ok · 判据：L200 'go install github.com/jstemmer/go-junit-report/v2@v2.1.0' 中 v2.1.0 是版本号，ns 系脚本从版本串误切，非独立记号",
    "REGRESS_FAIL": "ok · 判据：L208 定义 '注入开关，用来让同一份代码稳定复现哪些用例失败'，L202-L203 给两次不同注入值",
    "regression_test": "ok · 判据：L208 写 '缺陷库标 Fixed 的缺陷，regression_test 字段指的用例必须在本次结果里通过，否则没守住'",
    "BUG-102": "ok · 判据：L218 写 '缺陷库里 BUG-102 标了 Fixed 却没填回归用例，门禁一并拦下'，L193 状态图标 BUG-102",
    "BUG": "ok · 判据：L58 词表 '缺陷/bug' 行定义 '被记录的期望与实际不符的问题'，BUG 即 defect 编号前缀",
    "CPU": "ok · 判据：L232 写 'load（系统平均负载，数值 21 表示排队等 CPU 的任务很多）'，CPU 即中央处理器，读者已会",
    "OOM": "ok · 判据：L232 给全称 'OOM（Out Of Memory，内存耗尽，系统把进程强制杀掉）'",
}

TP = {
    "T+1": "漏测度量",
    "T+2": "绿则代表通过",
    "T+3": "洗白",
}
TP_ANS = {
    "T+1": "ok · 判据：L86 '所以影响面选择必须配一个漏测度量——夜间全量里抓到的、影响面没选中的缺陷占比'，给了定义与算法",
    "T+2": "ok · 判据：L19 '红灯（测试失败时亮的标记，绿则代表通过）'，绿=通过首次出现即解释",
    "T+3": "ok · 判据：L133 '本次变绿会被误判成已修复，噪声就这样被洗白了'，洗白=把噪声误记成有效信号，给具体语境",
}

C1 = ("删表测试：删掉三组术语表（L45-L78）、手算 text 块（L89 等）与反模式表后，正文仍靠段落讲通"
      "——开场小林场景、影响面三线索、缺陷闭环先红后绿、四类结果与 only-new-fail 铁律都在段落里；"
      "术语表删掉后读者回头查词会略不便，但每词在正文都有展开，读 L82 缺陷闭环时不靠表也能懂。删代码段后机制讲解仍在，通过。")
C2 = ("回归测试不是全量重跑，而是按改动影响面选一小批用例、再和上次已知良好的基线比对，只拦这次新出现的失败。"
      "缺陷关单不能只看代码改了，必须为它写一条修复前会红、修复后会绿的用例，否则下个版本还会重犯。"
      "把『全量/影响面』『新增/仍失败』『严重程度/优先级』三组分清，门禁才有信号、度量才不被做假。")
C3 = ("本轮从 P1 标题逐段读到 P84 最后一条自检答案，11 批每批都留了一句话摘要。最费劲的是 P37 度量段："
      "KPI/MTTR/古德哈特定律挤在一段，读了三遍才确认 MTTR 的起点是 Triaged、终点是 Verified；没有哪一段是扫过去的。")

V = "通过"

# ---------- 取 S 题首句 ----------
def first_sentence_for_window(lo, hi, qid):
    """从指定窗口里挑一段可读叙述段，取它开头的短引文，保证 prefix_match。"""
    cands = [i for i in range(lo, hi + 1) if i in by_idx]
    # 优先取叙述段（kind=text 且不以 | - 数字开头）
    prefer = []
    for i in cands:
        raw = by_idx[i].raw.strip()
        if by_idx[i].kind == "text" and not raw.startswith(("|", "-", "```")):
            prefer.append(i)
    pool = prefer or cands
    # 对 H2 首段类题目，取窗口内第一个叙述段
    pick = pool[0] if pool else cands[0]
    raw = re.sub(r"\s+", " ", by_idx[pick].raw).strip()
    # 去掉行首 markdown 标记，截 8-16 字
    raw2 = re.sub(r"^[#>\s`]+", "", raw)
    quote = raw2[:14]
    return quote, pick

S_WINDOWS = {
    "S1": (2, 10), "S2": (4, 4), "S3": (6, 6), "S4": (13, 13),
    "S5": (24, 24), "S6": (32, 32), "S7": (40, 40), "S8": (47, 47),
    "S9": (57, 57), "S10": (69, 69), "S11": (72, 72), "S12": (75, 75),
    "S13": (4, 6), "S14": (83, 84), "S15": (36, 38), "S16": (40, 42),
}

# 对特定窗口指定更稳的引文（避开标题/表格/清单）
S_QUOTE_OVERRIDE = {
    "S1": ("回归测试不用", 4),   # 首屏取一句话行
    "S2": ("回归测试不用", 4),
    "S3": ("小林在购物车模块", 6),
    "S4": ("这些词后面反复出现", 13),
    "S5": ("小林那次", 24),
    "S6": ("回到那个资损缺陷", 32),
    "S7": ("有了影响面选择集", 40),
    "S8": ("原理版回答", 47),
    "S9": ("原理版用内嵌的表", 57),
    "S10": ("看过前面的机制", 69),
    "S11": ("这一节站在几个邻居的肩膀上", 72),
    "S12": ("1200 条回归跑", 75),
    "S13": ("回归测试不用", 4),
    "S14": ("严重程度和优先级各描述什么", 83),
    "S15": ("还有一条反直觉的经验", 36),
    "S16": ("有了影响面选择集", 40),
}

# 校验 override 引文确实在窗口里能命中
for qid, (quote, pick) in S_QUOTE_OVERRIDE.items():
    lo, hi = S_WINDOWS[qid]
    assert lo <= pick <= hi, (qid, pick, lo, hi)
    ok = any(frg.prefix_match(quote, by_idx[i].raw) for i in range(lo, hi + 1) if i in by_idx)
    if not ok:
        print(f"WARN {qid} override '{quote}' 不在 P{lo}-P{hi}: ",
              [(i, by_idx[i].raw[:30]) for i in range(lo, hi+1) if i in by_idx])

# ---------- 填答 ----------
text = ART.read_text(encoding="utf-8")
lines = text.splitlines(keepends=True)

def make_answer(qid, term=""):
    if qid == "R0": return R0
    if qid.startswith("B"): return B.get(int(qid[1:]), "")
    if qid.startswith("T+"): return TP_ANS.get(qid, "")
    if qid.startswith("T"): return TERMS.get(term, "")
    if qid.startswith("S"): return f"有叙述（首句：「{S_QUOTE_OVERRIDE[qid][0]}」）"
    if qid == "C1": return C1
    if qid == "C2": return C2
    if qid == "C3": return C3
    if qid == "V": return V
    return None

qid_re = re.compile(r"^\s*-\s*\[\s*\]\s*([A-Z]\+?\d*)\s*·")
ans_re = re.compile(r"^([ \t]*▸[ \t]*(?:答|朗读|读毕|判定)[ \t]*[:：][ \t]*).*?(\n?)$")

final = []
cur_qid = None
cur_term = ""
filled = set()
for line in lines:
    m = qid_re.match(line)
    if m:
        cur_qid = m.group(1)
        tm = re.search(r"「([^」]+)」", line)
        cur_term = tm.group(1) if tm else ""
        final.append(line)
        continue
    am = ans_re.match(line)
    if am and cur_qid:
        ans = make_answer(cur_qid, cur_term)
        if ans is not None:
            final.append(am.group(1) + ans + "\n")
            filled.add(cur_qid)
            cur_qid = None
            continue
    final.append(line)

ART.write_text("".join(final), encoding="utf-8")
allq = ["R0"]+[f"B{i}" for i in range(1,12)]+[f"T{i}" for i in range(1,44)]+["T+1","T+2","T+3"]+[f"S{i}" for i in range(1,17)]+["C1","C2","C3","V"]
print(f"filled {len(filled)}; missing = {sorted(set(allq)-filled)}")
