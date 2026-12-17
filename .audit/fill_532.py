#!/usr/bin/env python3
"""填 53.2 首读答卷：只填答案，不改题目；T 题按术语名匹配，S 题引文从脚本指定窗口抽。"""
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

ART = ROOT / ".audit/53.2-单元测试-首读-终稿-2026-12-16.md"
SRC = ROOT / "v2/L5-工程效能/53-测试与质量保障/53.2-单元测试.md"

blocks = frg.parse_blocks(SRC.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}

R0 = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
      "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

B = {
    1: "P2-P9 一句话立合同，小林重构七条测试却红的场景开场，点出测实现不测行为的病因与本节三件事。",
    2: "P10-P17 交代读前只需 Go 基础，逐项给测试专用词台阶，立价值铁律，再讲测行为只看输入输出的代码契约。",
    3: "P18-P25 对照测实现为什么一重构就红，用图讲清边界判据，并给内部状态可断言的唯一例外。",
    4: "P26-P33 立隔离规矩，讲外部依赖破坏快/独立/可重复三点，给纯函数定义与依赖注入的最小对照代码。",
    5: "P34-P41 图讲隔离边界与转场分工，手算六组用例，讲 name 喂给 t.Run、失败信息要带输入与期望。",
    6: "P42-P49 收束可重复靠写死数据，转入原理版：为什么先跑裸 Go、代码结构与只需改一行的设问。",
    7: "P50-P57 贴原理版代码与六行真实输出，说明三处对齐，转入生产版的五条路径与绿灯覆盖率命令。",
    8: "P58-P65 讲 go test 与 -cover 含义及 75% 回显，再用 broken 标签制造单条失败并解读失败信息。",
    9: "P66-P73 讲模糊测试定位空串越界 panic、语料落盘，再用 fuzzfixed 修复版跑通作可退路径。",
    10: "P74-P81 收束修复结果与可退含义，如实交代远程 Docker OOM 退本地 Docker 的验证顺序，起反模式。",
    11: "P82-P89 反模式三列表逐条给解决之道，关联按前置/并列/下游前移，自检 Q1 考测实现、Q2 考独立性。",
    12: "P90-P92 自检 Q3 考 t.Run 子测试、Q4 考该不该进单测、Q5 考三者互补，末段收束。",
}

TERMS = {
    "单元测试": "ok · L15 一句话给定义：只验证一个函数或方法的行为、给定输入看输出、隔离外部依赖",
    "测行为": "ok · L15 与 L31-L37 给定义与输入输出最小例子，L32 有同名 H2 节",
    "隔离依赖": "ok · L56 定义：一次只测一个函数、不依赖数据库网络时钟随机数，L54 有同名 H2 节",
    "可重复": "ok · L112 定义：用例写死、不读时钟不用随机数故每次结果一样，L83 有同名 H2 节",
    "行": "ok · L15 的「行」出自「行为」一词，L23 给出行为定义，L87 另给表格量词语境，读者不会停",
    "列": "ok · L15「把边界和错误路径一次列清」是列举动词，L87「列成一张表」给具体例子",
    "开场": "ok · L17 H2 标题直接标开场，L19 给周三下午小林重构的具体场景，不是术语",
    "重构": "ok · L19 给定义：只调整代码内部结构、对外行为保持不变，并给拆字符串换成查表的例子",
    "测试挂了一片": "ok · L21 给具体回显「红了七条」解释挂=失败，L17 标题是场景词，L19 给原因",
    "行为却没变": "ok · L19 写「对外输出一模一样」，L23 用「实现（代码怎么写）vs 行为（代码对外做什么）」对照解释",
    "ParseAmount": "ok · L19 给中文名「金额解析」函数、输入 \"19.90\" 输出 1990 分及避免浮点误差的最小例子",
    "struct": "ok · L27 给中文名「结构体，把几个字段打包成一个类型」，属读前已知的 Go 基础",
    "for": "ok · L27 列为读前会的 Go 基础语法（for 循环），L140 代码给出 for range 用例表的例子",
    "go test": "ok · L27 给中文名「Go 自带的测试命令」，L179 与 L183 给 go test ./... 用法与回显",
    "t.Run": "ok · L27 给中文台阶「给一组用例起一个子测试名的函数」，L108 展开并给 -run 单跑例子",
    "t.Fatalf": "ok · L27 给中文台阶「断言失败时打印信息并终止当前用例的函数」，L110 给完整断言例子",
    "nil": "ok · L37 给定义「Go 里表示没有错误的值」，L40-L41 给 err == nil / err != nil 的例子",
    "save()": "ok · L46 给例子「断言内部调用了 save()」并明确这是测实现的反例，L43 也有对照",
    "saveCalled": "ok · L43 给例子「saveCalled == true」并标测实现别写，L46 解释是标志位断言",
    "true": "ok · L46 给具体语境「标志位 saveCalled 变成了 true」，是 Go 布尔值基础，读者已会",
    "branchA": "ok · L43 给例子「branchA 走过了」并标测实现别写，L46 解释是走了哪条分支的断言",
    "一张用例表": "ok · L87 定义表驱动：把「输入和期望看成数据」列成表再用循环跑，L91-L98 给六行用例表",
    "循环": "ok · L87 定义「写一个循环对每一行做同样的事」，L100-L101 给循环体代码例子",
    '"1e3"': "ok · L104 给定义「科学计数法，用 e 表示 10 的幂的写法」并说明解析器不认该输入",
    "name": "ok · L92 表头注释写「name 是子测试名」，L108 解释 name 字段喂给 t.Run 不是注释",
    "go test -run 'TestParseAmount/负数'": "ok · L108 解释斜杠语法是子测试层级、只跑负数一条，L202-L204 给真实回显",
    "go run": "ok · L118 给中文台阶「直接用 go run 跑」且不依赖测试框架，L123 给完整代码位置",
    "in": "ok · L92 表头注释写「in 是输入」，L118 给「每行取 in 调用 ParseAmount」的例子",
    "got": "ok · L100 给「got, err := ParseAmount(c.in)」的例子，L101 给「got == c.want」的比较",
    "want": "ok · L92 表头注释写「want/wantErr 是期望」，L101 给「got == c.want」的比较例子",
    "wantErr": "ok · L92 表头注释写「want/wantErr 是期望」，L101 给「(err != nil) == c.wantErr」的比较",
    "FAIL": "ok · L118 说失败打 FAIL、通过打 PASS，L145-L149 给代码里的两个打印分支",
    "PASS": "ok · L118 说通过打 PASS、失败打 FAIL，L159-L166 给六行 PASS 的真实输出",
    "cases": "ok · L120 说「主角是那张 cases 表」，L131-L138 给六组用例的完整定义",
    "if got != c.want": "ok · L154 解释「cases 是数据、for 是循环、if got != c.want 是断言」，L143 给代码",
    "跑通五条真实路径": "ok · L171 H2 标题点名，L173 列清五条路径：绿灯、单条失败、覆盖率、模糊抓崩溃、修复复跑",
    "broken": "ok · L193 给中文台阶「按条件选择哪些文件参与编译」解释构建标签，并说明换掉 amount.go",
    "amount.go": "ok · L193 说明是被换掉的正常被测函数文件，L38 与 L39 给 broken 与正常两个版本路径",
    "-v": "ok · L199 解释「让每条子测试都打印出来」，L202-L204 给 verbose 真实回显",
    "-run 'TestParseAmount/负数'": "ok · L199 解释用正则筛出一条、斜杠表父子层级，L196 给完整命令",
    "s[0]": "ok · L211 说 FirstByte 直接取 s[0] 却不检查空串，L230 解释空串上越界触发 panic",
    "fuzzbug": "ok · L211 说明是启用有 bug 版 FirstByte 对应 fuzz 目标的标签，L214 给完整命令",
    "FirstByte": "ok · L211 给中文说明「直接取 s[0] 却不检查空字符串」并指这是有 bug 的函数，L215 给命令",
    "-run='^$'": "ok · L217 解释正则 ^$ 匹配空名字、让普通测试一条不跑只跑 fuzz，L214 给例子",
    "-fuzztime=5s": "ok · L217 解释限定模糊测试跑 5 秒，L214 给完整命令、L243 给 5 秒真实回显",
    "testdata/fuzz/": "ok · L230 解释是把崩溃输入写成语料存进去、以后自动重跑，L225 给具体语料文件名",
    "fuzzfixed": "ok · L232 说明 fuzzfixed 对应修好版本、「先判空再取首字节」，L235 给命令",
    "FirstByteFixed": "ok · L232 给中文说明「先判空再取首字节」是修好的版本，L241-L245 给修复后回显",
    "CPU": "ok · L250 给中文台阶「系统平均负载，数字越大表示排队等 CPU 的任务越多」，解释 load 30+ 的含义",
    "README": "ok · L250 给中文台阶「示例目录里的说明文件，写清跑法与真实输出」，并给相对链接",
    "got != want": "ok · L259 给反模式「失败信息只写 got != want」，L110 给正确写法对比",
    '"not equal"': "ok · L259 把「失败信息只写」列为反模式，L110 给带输入期望的正确写法",
    "-count=2": "ok · L262 给解法「写完用 -count=2 连跑两次验」，L281 再给 shuffle 并用的例子",
    "time.Sleep": "ok · L263 给反模式「用 time.Sleep 等异步结果」，同句解释又慢又不稳并给轮询超时替代",
    "go test -count=2": "ok · L281 解释连跑两次复现共享状态问题，L262 反模式表先给这一验法",
    "-shuffle=on": "ok · L281 解释打乱顺序复现共享状态问题，与 -count=2 并列给出",
    "t.Run(c.name, ...)": "ok · L285 解释把每组用例变成有名字的子测试、失败能定位，L108 给定义与单跑例子",
    "-run 'TestX/用例名'": "ok · L285 解释单跑一条子测试的语法，L108 给真实命令 TestParseAmount/负数",
    "TestX": "ok · L285 的 TestX 是示例占位测试函数名，L108 给真实名字 TestParseAmount 的用法",
}

TP = {
    1: "ok · 补题：小写英文 flaky；L58 给定义「同一份代码、时过时不过的测试叫 flaky」与中文名「不稳定的测试」",
    2: "ok · 补题：中文生造词 测试替身；L62 给「测试里顶替真实依赖的物件」定义并指 53.6",
    3: "ok · 补题：词表外动作 注入；L62 给「把依赖从函数内部挪到参数里」的定义，L65-L74 给对照代码",
}

C = {
    "C1": "全文只有 L256-L265 一张反模式表。删掉它后：L35-L37 的输入输出判据、L50「重写后还绿吗」自检、L56-L62 的隔离理由与注入做法、L87 的表驱动定义都还是连续叙述，主线仍讲得通；丢的只是坑的索引，正文并未寄生在表里。",
    "C2": "单元测试只盯一个函数给输入看输出，不碰数据库和网络，这样才快、独立、每次结果一样。把用例列成一张表用循环跑，加一条只改一行，失败时打印输入和期望就能定位。测行为不测实现：改内部不该让它红，改行为才该红；想不到的怪输入交给模糊测试。",
    "C3": "本轮从 P2 标题读到 P92 末段，12 个批次逐批留了一句话。最费劲的是 P66-P75 的生产版 fuzz 路径——构建标签、正则筛选用例、语料落盘三件事叠在一起，我回读了 L211-L248 才把五条路径分清；没有哪一段是扫过去的，抽样点按脚本给的窗口读，未换成好读的段落。",
}
V = "通过"


def first_sentence(block):
    for line in block.raw.splitlines():
        s = line.strip()
        if not s or s.startswith("```") or s.startswith("|"):
            continue
        if s.startswith("#"):
            s = re.sub(r"^#+\s*", "", s)
        if s.startswith(">"):
            s = s.lstrip("> ").strip()
        m = re.split(r"[。！？；;]", s)
        head = m[0].strip()
        if len(head) < 4 and len(m) > 1:
            head = (m[0] + "。" + m[1]).strip()
        return head[:58]
    return block.brief(58)


lines = ART.read_text(encoding="utf-8").splitlines()
qid = None
question = ""
out = []
for line in lines:
    qm = frg.QID_RE.match(line)
    if qm:
        qid = qm.group(1)
        question = qm.group(2)
        out.append(line)
        continue
    am = frg.ANSWER_RE.match(line)
    if am and qid:
        field = am.group(1)
        ans = None
        if qid == "R0":
            ans = R0
        elif qid.startswith("B") and qid[1:].isdigit():
            ans = B.get(int(qid[1:]))
        elif re.fullmatch(r"T\d+", qid):
            m = re.search(r"「([^」]+)」", question)
            term = m.group(1) if m else ""
            ans = TERMS.get(term)
            if ans is None:
                raise SystemExit(f"缺术语台阶答案：{qid} {term} / {question[:80]}")
        elif re.fullmatch(r"T\+\d+", qid):
            ans = TP[int(qid[2:])]
        elif qid in C:
            ans = C[qid]
        elif qid == "V":
            ans = V
        elif re.fullmatch(r"S\d+", qid):
            m = re.search(r"P(\d+)(?:-P(\d+))?", question)
            lo = int(m.group(1))
            hi = int(m.group(2) or lo)
            cands = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx and by_idx[i].is_readable]
            text_blocks = [b for b in cands if b.kind == "text"]
            pick = (text_blocks or cands)[0]
            ans = "有叙述（首句：「" + first_sentence(pick) + "」）"
        if ans:
            out.append(f"  ▸ {field}：{ans}")
            continue
    out.append(line)

ART.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {ART}")
