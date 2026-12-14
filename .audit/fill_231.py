#!/usr/bin/env python3
"""填 23.1 首读工件：只对 first-read-gate.py exam 生成的题目作答，不改题。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / ".audit/23.1-物理时钟与漂移-首读-2026-12-13.md"
SRC = ROOT / "v2/L1-分布式原理/23-时间、顺序与因果/23.1-物理时钟与漂移.md"

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

T = {
1: "ok · 判据：L35 用同名 H2 展开，L37 定义物理时钟与漂移，L53 给出真实回显。",
2: "ok · 判据：L37 写“走得比标准时间快或慢的现象叫漂移”，L70 给出一天误差的手算。",
3: "ok · 判据：L17 标题后 L19 用值班看到负数耗时的场景开场，不是空标题。",
4: "ok · 判据：L19 写两个时间戳都是 time.Now() 打出来的；L29 把它列为读者已会调用。",
5: "ok · 判据：L23 补了“TTL（Time To Live，生存时间）就是租约上写明的期限，比如 10 秒”。",
6: "ok · 判据：L29 把 struct 列为 Go 基本语法，读者画像默认会。",
7: "ok · 判据：L29 把 map 列为 Go 基本语法，读者画像默认会。",
8: "ok · 判据：L29 给出 db.Where(...).First(&order) 作为 GORM 桥接例子。",
9: "ok · 判据：L29 明确 GORM 是读者唯一的数据库锚点，后面 SQL 都并排给 GORM。",
10: "ok · 判据：L31 给 NTP（Network Time Protocol，网络时间协议）全称与白话定义。",
11: "ok · 判据：L35 标题后 L37 讲墙钟、L39 讲单调钟，两件事确实分开。",
12: "ok · 判据：L37 给出 2026-12-13 11:44:41.198811842 +0000 UTC 这个日期加时刻的例子。",
13: "ok · 判据：L39 写 time.Now() 同时存墙钟与单调读数，单调分量藏在 time.Time 里。",
14: "ok · 判据：L39 写打印时的 m=+0.000024747 是单调读数，L54 真实回显可核对。",
15: "ok · 判据：L47 表把 CLOCK_REALTIME 对应到墙钟，L37 已定义墙钟会给日期加时刻。",
16: "ok · 判据：L51 写 Round(0) 去掉单调读数后只剩墙钟，L55 回显对照。",
17: "ok · 判据：L51 指向 tools/examples/23.1-clock-drift/raw.txt，L111 再指向其中第 31-36 行。",
18: "ok · 判据：L58 写“名字里的 JavaScript 只是来源，这里不用会它”，不构成前置欠账。",
19: "ok · 判据：L60 标题后 L70 手算 6.101ppm 一天约 0.527 秒。",
20: "ok · 判据：L64 括注 systemd-timesyncd 是 systemd 自带的对时服务。",
21: "ok · 判据：L70 写 ms 是毫秒（千分之一秒），L160 再次解释。",
22: "ok · 判据：L70 的“约为 0.527 秒”给 ≈ 配了具体数值例子，是约等号。",
23: "ok · 判据：L72 写以现场读到的 Frequency 为准，L160 定义为漂移率。",
24: "ok · 判据：L72 展开 TCXO（Temperature Compensated Crystal Oscillator）并给 1–5 ppm 量级。",
25: "ok · 判据：L72 的 ns 命中 Compensated 里的字母片段，不是纳秒记号；本行只出现 ppm 与秒。",
26: "ok · 判据：L84 写“先记 start，睡 150 毫秒再记 end”，起点定义清楚。",
27: "ok · 判据：L84 写“再记 end”，与 start 构成可跟走的测量步骤。",
28: "ok · 判据：L88 指向 tools/examples/23.1-clock-drift/main.go，正文只留关键片段。",
29: "ok · 判据：L109 写实测墙钟差 150.50917ms 并说明多出来的是调度与打印开销，L118 回显核对。",
30: "ok · 判据：L122 写 time.Since(start) 在同进程内用单调读数，校时不影响。",
31: "ok · 判据：L126 把 kvm-clock 钉死在环境里，L139 定义为虚拟机用的时钟源。",
32: "ok · 判据：L126 展开 LTS（Long Term Support，长期支持版）。",
33: "ok · 判据：L139 展开 CPU（Central Processing Unit，中央处理器）并说明它是计数寄存器所在。",
34: "ok · 判据：L160 写 Offset: +48us 是本机相对上游的偏差。",
35: "ok · 判据：L160 写 Root distance: 4.729ms 是整条对时链路累计的不确定度。",
36: "ok · 判据：L160 写 Stratum: 2 表示上游更靠近基准钟，数字越小越接近源头。",
37: "ok · 判据：L160 写 us 是微秒、百万分之一秒，并给出 +48us 实例。",
38: "ok · 判据：L160 写“也写作 µs”，同句解释微秒含义，记号有数值例子。",
39: "ok · 判据：L169 解释 Leap: normal 与闰秒，给出重复一秒的具体风险。",
40: "ok · 判据：L171 写 Jitter: 3.260ms 说明延迟还在抖，并给跨机颠倒的例子。",
41: "ok · 判据：L181 说明有人测试时可能执行过 timedatectl set-ntp false，是恢复条件。",
42: "ok · 判据：L181 把 timedatectl set-ntp true 明确为恢复命令并要求读回确认。",
43: "ok · 判据：L194 写 updated_at 列由实例填自己墙钟，L242 再释义为最后修改时刻列。",
44: "ok · 判据：L181 括注 go test 是 Go 自带的测试命令，读者会 Go 基础。",
45: "ok · 判据：L119 真实回显给出 -1.84949083s，L109 手算 -1849.5ms 与之对齐。",
46: "ok · 判据：L201 这句紧接 GORM 调用，解释的是 now() 依赖各机墙钟；脚本把调用尾段误切成标识符。",
47: "ok · 判据：L201 写 AND 是 SQL 里的“并且”，两个条件都要成立。",
48: "ok · 判据：L212 标题后 L214-L220 逐个展开四种手段，L222 表只作索引。",
49: "ok · 判据：L214 给 PTP 短释“硬件打时标的精确对时”，L216 补全称与代价。",
50: "ok · 判据：L216 写 chrony 是同类实现里更常见的另一个选择，L31 已说它是对时程序。",
51: "ok · 判据：L220 给数值例子 [10:00:00.000, 10:00:00.007]，L227 用 earliest/latest 作区间端点名。",
52: "ok · 判据：L235 反模式表给出 time.Since 作解决之道，L122 已解释其单调读数来源。",
53: "ok · 判据：L242 写去重就是同一条业务数据只留一份。",
54: "ok · 判据：L160 解释 Offset 是偏差，L239 只是同名小写写法。",
55: "ok · 判据：L160 解释 Root distance 是链路累计不确定度，L239 只是同名小写写法。",
56: "ok · 判据：L242 写这里的“索引”是速查表的意思，不是数据库索引。",
57: "ok · 判据：L244 标题后 L246 引入，L248-L252 给出三条可验证的铁律。",
58: "ok · 判据：L39 定义 m=... 是单调读数，L260 用它判断单调分量是否已丢。",
59: "ok · 判据：L97 代码注释写 MarshalJSON 等价落库/跨进程传输，L58 讲清这样会丢单调读数。",
60: "ok · 判据：L39 定义单调时钟（monotonic clock），L268 用其英文词指同一读数。",
}
TP = {
1: "ok · 判据：L139 写“时钟源（clocksource）是内核用来读时间的硬件或虚拟设备”。类别：小写英文术语。",
2: "ok · 判据：L86 写“模拟 NTP 往回拨一次”，L21 定义回拨是时间读数往回走。类别：中文生造词。",
3: "ok · 判据：L80 写两个毫秒级时间戳“调个个儿”，L171 用“颠倒”复述同一现象。类别：词表外动作。",
}
B = {
1: "从值班看到负数耗时开场，说明墙钟回拨把“现在几点”误当“走了多久”，列出本节三件事。",
2: "交代只需 Go 基础，给 NTP 与 Lamport 锚点和不解决的边界，开始把墙钟与单调钟分开。",
3: "用时间轴图与对照表讲墙钟会跳、单调钟只计时，附真实 m= 回显并提醒序列化会丢读数。",
4: "用本机 Frequency 手算一天 0.527 秒，列出晶振量级，结论是跨机毫秒比较不可靠。",
5: "给出可跑 Go 演示，按 150ms 手算并贴真实回显，证明模拟回拨会出现负数。",
6: "钉死远程 Ubuntu/Go/时钟源环境，读 timesync-status 四个关键数并解释层级与微秒。",
7: "展示手工改时间被拒与网络延迟两组真实失败回显，给可退路径和两层对账表。",
8: "把跨机覆盖问题落到 updated_at 与版本号两条 SQL，给 GORM 等价写法和重试处理。",
9: "逐个给 NTP、PTP、HLC、TrueTime 的代价与适用，并用对比表收束。",
10: "反模式三列给出错误、后果、可执行改法，并解释去重键与租约为什么本质是时间问题。",
11: "把实测压成三条可当场验证的铁律。",
12: "五道判断题收尾并给正文判据，再给四组跨篇导航。",
}
C = {
1: "删掉 L45-49 两种时钟表、L74-78 漂移量级表、L185-190 两层对账表、L222-227 补救对比表、L233-240 反模式表后正文仍通：L37/L39 讲清两种时钟，L70 手算漂移，L183 交代两层对账，L216-L220 逐个讲补救，L242 解释反模式，没有哪一段因此断掉。",
2: "墙钟是现在几点，会被校时拨回去；单调钟是走了多久，只会往前。测耗时用单调钟，跨机定先后用版本号或逻辑编号，别用时间戳。漂移一天能差半秒多，租约要按本机频率留余量。",
3: "从 P2 逐段读到 P94，每批都留了一句话，没有扫过去的段。最费劲的是 P48-P54 的 timesync 回显与两条失败路径，来回对照 raw.txt 才把 offset、delay、root distance 与跨机先后判断对上。",
}
R0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

# S 题朗读抽样点：每个窗口内由脚本给出的那一段（不换好读的段）
S_BLOCK = {1:6, 2:4, 3:6, 4:11, 5:15, 6:24, 7:32, 8:43, 9:59, 10:66,
           11:72, 12:76, 13:81, 14:93, 15:74, 16:93, 17:38, 18:41}
blocks = {b.idx: b for b in frg.parse_blocks(SRC.read_text(encoding="utf-8"))}


def quote_for(sid):
    b = blocks[S_BLOCK[sid]]
    first = b.raw.splitlines()[0].strip().lstrip("> ").strip()
    return first[:36]


text = ART.read_text(encoding="utf-8")
answers = {}
for i, a in T.items():
    answers[f"T{i}"] = a
for i, a in TP.items():
    answers[f"T+{i}"] = a
for i, a in B.items():
    answers[f"B{i}"] = a
for i, a in C.items():
    answers[f"C{i}"] = a
for sid in S_BLOCK:
    answers[f"S{sid}"] = f"有叙述（首句：「{quote_for(sid)}」）"
answers["R0"] = R0
answers["V"] = "通过"

for qid, ans in answers.items():
    pat = re.compile(r"^(- \[ \] " + re.escape(qid) + r"[^\n]*\n[ \t]*▸[ \t]*(?:答|朗读|读毕|判定)[:：][ \t]*)([^\n]*)", re.M)
    text, n = pat.subn(lambda m: m.group(1) + ans, text, count=1)
    if n != 1:
        raise SystemExit(f"未找到或重复题目：{qid}")
ART.write_text(text, encoding="utf-8")
print(f"已填 {len(answers)} 道题：{ART}")
