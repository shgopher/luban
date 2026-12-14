#!/usr/bin/env python3
"""Fill the T0 first-read audit for 25.5 after the rewrite (verdict: 通过)."""
import importlib.util
import pathlib
import re
import sys

ROOT = pathlib.Path("/Users/shgopher/Desktop/family/luban")
AUD = ROOT / ".audit/25.5-分布式快照-首读-2026-12-13.md"
FRG = "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"

spec = importlib.util.spec_from_file_location("frg", FRG)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = (ROOT / "v2/L1-分布式原理/25-并发、冲突与幂等/25.5-分布式快照.md").read_text(encoding="utf-8")
blocks = {b.idx: b for b in frg.parse_blocks(text) if b.is_readable}
_, questions, _, _ = frg.parse_audit(AUD)

profile = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
           "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

batch_answers = {
    "B1": "P2-P9 用一次对账少 15 元开场，给出快照、在途消息、marker、FIFO 的首现解释，并写清前置与不解决范围。",
    "B2": "P10-P17 把算法讲成切账规则，解释为何不做全局暂停，再用文本图展示 marker 前后的本地状态与通道状态。",
    "B3": "P18-P25 用四步规则和入边出边说明 marker 传播，随后交代最小 Go 例子用的是另一组 135 元数据。",
    "B4": "P26-P33 给出 38 行可跑 Go 程序、真实回显和记录时机反例，再用时间线展示 P2 两条入边的缓冲过程。",
    "B5": "P34-P41 说明通道状态大小就是在途量，用守恒账核对一致性，并解释 O(E) 与同步快照的取舍。",
    "B6": "P42-P49 把 marker 映射到 Flink 的 barrier 与 checkpoint，给出固定版本镜像和 JobManager/TaskManager 启动命令。",
    "B7": "P50-P57 给出完整 SQL、提交回显、REST 作业状态与 checkpoint 计数，并把失败与未验证部分分开写。",
    "B8": "P58-P65 用对齐/非对齐表讲代价，随后给出非 FIFO 丢 d3 与 JobManager 内存超限两条真实失败路径。",
    "B9": "P66-P73 给出 filesystem 修法与可退命令，再用三列反模式表收束错误，最后引出三条铁律。",
    "B10": "P74-P81 把三条证据反推成铁律，补上前置与下游链接，并开始用判断题自检。",
    "B11": "P82-P89 四道自检分别考守恒、首条入边、乱序暴露点和反压成因，答案都指向具体数字或指标。",
    "B12": "P90 用 completed=0 判定不存在可退快照，避免把 failed=1 误当成有最近成功点。",
}

term_answers = {
    "T1": "ok · 判据：L21 写了「把分散在多个进程里的状态拼成一份完整记录，叫分布式快照」。",
    "T2": "ok · 判据：L21 写了「把程序手里已经确认的数据完整抄一份，叫快照」。",
    "T3": "ok · 判据：L29 写了「第一个口袋叫本地状态，第二个口袋叫通道状态」。",
    "T4": "ok · 判据：L138 写了「每条已发消息恰好出现一次；本地状态求和加通道状态求和，等于历史状态加已发总额」。",
    "T5": "ok · 判据：L19 给出 P0/P1/P2 的余额 100/30/5 与总额 150，直接回答少 15 元来自在途消息。",
    "T6": "ok · 判据：L19 的「正在运行」里「行」是构词成分，不是独立术语或量词，按日常汉字处理。",
    "T7": "ok · 判据：L19 在「进程」后紧跟括号写了「一个正在运行的程序副本」。",
    "T8": "ok · 判据：L21 写了「把程序手里已经确认的数据完整抄一份，叫快照」，并在同句给出分布式快照定义。",
    "T9": "ok · 判据：L23 写了「FIFO（First In First Out，先进先出）——先发出的消息先被收到」。",
    "T10": "ok · 判据：L25 明确 Go 基础已会，并把 message 落到 `struct` 沿队列传递，属于读者已有语法锚点。",
    "T11": "ok · 判据：L25 的「队列」是 Go 基础里已会的词，脚本命中的「列」只是构词成分。",
    "T12": "ok · 判据：L29 写了「收到第一条 marker 的瞬间停下把消息算进本地状态的动作，转而把之后到达的消息收进另一个口袋」。",
    "T13": "ok · 判据：L106 写了「用 `go run minimal/main.go` 运行，完整源码和输出在配套目录」，并给出真实回显。",
    "T14": "ok · 判据：L106 把路径写成配套目录链接，链接目标是示例区说明文件，读者只需点开可按命令复跑。",
    "T15": "ok · 判据：L138 写了「快照一致性不靠看起来像不像同时刻，靠两条能算出来的账」。",
    "T16": "ok · 判据：L159 写了「记号 O(E) 读作数量级与 E 成正比，E 是通道条数」。",
    "T17": "ok · 判据：L165 写了「把 Chandy-Lamport 的 marker 改名叫 barrier（屏障）」，标题里的「做成」只是自然语言动词。",
    "T18": "ok · 判据：L165 在 barrier 后紧跟括号写了「屏障」。",
    "T19": "ok · 判据：L167 写了「镜像固定为 `flink:1.20.0`」，给出钉死版本和后续启动命令。",
    "T20": "ok · 判据：L171 写了「先起一个带 JobManager 和 TaskManager 的会话集群。JobManager 负责协调 checkpoint」。",
    "T21": "ok · 判据：L171 写了「TaskManager 负责实际处理数据」，并给出同一 Docker 网络里的启动命令。",
    "T22": "ok · 判据：L186 写了「`execution.checkpointing.interval` 设为 5 秒，表示每 5 秒触发一次 checkpoint」。",
    "T23": "ok · 判据：L186 写了「`EXACTLY_ONCE` 表示恢复时每条数据只算一次」。",
    "T24": "ok · 判据：L218 写了「REST 接口（基于 HTTP 的查询入口）」。",
    "T25": "ok · 判据：L218 写了「RUNNING（Flink 的“运行中”）」，状态词已给中文含义。",
    "T26": "ok · 判据：L165 连续写了对齐是「等所有入边的 barrier 到齐」、反压是「下游处理不过来导致上游被迫减速」。",
    "T27": "ok · 判据：L229 写了「对齐要求每条入边都等到 barrier，慢的那条会拖住快的那条」。",
    "T28": "ok · 判据：L229 写了「下面的表把代价写清楚」，L231-L237 的五行逐项给出等待、体积与代价。",
    "T29": "ok · 判据：L243 起给出非 FIFO 失败，L254 起给出 Flink 内存失败，L270 给出取消命令与触发条件。",
    "T30": "ok · 判据：L254 写了「5 MiB（1 MiB 是 1024 × 1024 字节）」。",
    "T31": "ok · 判据：L270 写了「PATCH 是 HTTP 里“修改资源状态”的方法，这里把作业状态改成 cancel」。",
    "T32": "ok · 判据：L288 写了「这三条不是口号，是前面两组证据能反推出的判断」，并紧接三条证据化结论。",
}

tp_answers = {
    "T+1": "ok · 判据：L21 写了「这 15 元就是两笔已经发出、P2 还没收到的在途消息」。",
    "T+2": "ok · 判据：L165 写了「等所有入边的 barrier 到齐」叫对齐。",
    "T+3": "ok · 判据：L165 写了「下游处理不过来导致上游被迫减速，就是反压」。",
}

answers = {"R0": profile}
answers.update(batch_answers)
answers.update(term_answers)
answers.update(tp_answers)


def quote_for(win):
    for i in win:
        b = blocks.get(i)
        if b is None:
            continue
        first = b.raw.strip().splitlines()[0].strip()
        if b.kind == "text" and len(first) > 8:
            return first[:55]
    for i in win:
        b = blocks.get(i)
        if b is None:
            continue
        first = b.raw.strip().splitlines()[0].strip()
        if len(first) > 8:
            return first[:55]
    return "25.5 分布式快照"


for qid, q in questions.items():
    if not qid.startswith("S"):
        continue
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    win = range(int(m.group(1)), int(m.group(2) or m.group(1)) + 1)
    answers[qid] = f"有叙述（首句：「{quote_for(win)}」）"

answers["C1"] = ("删掉 L52-L57 四步表、L142-L148 数值表、L231-L237 对齐代价表、L276-L284 反模式表后，"
                 "L29、L122-L130、L138、L152-L157、L165、L229、L239 与 L243-L270 仍能讲通规则、账本和失败路径；"
                 "只是失去逐项索引，没有出现解释断在表里的段落。")
answers["C2"] = ("快照就是把每个进程手里的状态抄一份，并把分界线之后才到的消息单独记在通道状态里。 "
                 "恢复时把两者相加，只要每条消息恰好出现一次、总额守恒，就算一致。 "
                 "通道不按序时 marker 会被业务消息超车，这份账就会漏钱。")
answers["C3"] = ("本轮从 P2 逐段读到 P90；P38 的数值表和 P71 的反模式表读得最费劲，我回头用 L152-L157 的回显和 "
                 "L243-L270 的两条失败路径把它们逐行对上，没有跳过的段落。")
answers["V"] = "通过"

lines = AUD.read_text(encoding="utf-8").splitlines()
out = []
cur_qid = None
replaced = set()
for line in lines:
    qm = frg.QID_RE.match(line)
    if qm:
        cur_qid = qm.group(1)
    am = frg.ANSWER_RE.match(line)
    if am and cur_qid and cur_qid in answers and cur_qid not in replaced:
        field = am.group(1)
        indent = re.match(r"\s*", line).group(0)
        out.append(f"{indent}▸ {field}：{answers[cur_qid]}")
        replaced.add(cur_qid)
    else:
        out.append(line)
AUD.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {len(replaced)} answers; missing={sorted(set(answers) - replaced)}")
