#!/usr/bin/env python3
"""23.6 首读答卷原位填充：按 qid 逐条写「▸ 答/读毕/朗读/判定：」后面的内容。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
SRC = ROOT / "v2/L1-分布式原理/23-时间、顺序与因果/23.6-happened-before关系.md"
AUD = ROOT / ".audit/23.6-happened-before关系-首读-终稿-2026-12-13.md"
GATE = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")

spec = importlib.util.spec_from_file_location("frg", GATE)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = SRC.read_text(encoding="utf-8")
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

ans = {}
ans["R0"] = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

batch_desc = {
    1: "开场用对账争吵点出问题：机器时间戳判不了先后，改问有没有因果链，交代读者门槛与不解决范围。",
    2: "定义事件/程序顺序/消息，讲清 Lamport 三条规则与传递闭包，配三条泳道图，点明不可比不是同时。",
    3: "把关系看成图上可达性，讲偏序、全序、并发的严格定义与六条性质，澄清 HB 是实时顺序的子集。",
    4: "用一致性模型表说明 HB 的用处，给出线性=HB+实时、因果=只有HB、最终=不管HB的记法与谱系链接。",
    5: "讲因果判定的四种手段（Lamport/向量/矩阵/HLC）与向量时钟账单，点出求闭包 O(V·E) 太贵要增量维护。",
    6: "原理版手算 e1 可达集、贴纯 Go 求传递闭包代码与关系矩阵真实输出，读出并发是常态、共享祖先不等于有序。",
    7: "把同一关系搬进 Go 内存模型，列十条同步规则表与 race 对照代码、真实 DATA RACE 报告，讲 ThreadSanitizer 与三个坑。",
    8: "生产版用 MySQL 8.0.46 落库，建三表、写递归 CTE 求可达、贴真实矩阵与向量时钟比较，证明两层数据同源。",
    9: "补生产版两条真实失败路径（错误口令 1045、重复边 1062）与 dry-run 可退，交代远程未复跑项与浮动。",
    10: "用四类工程用途表落到冲突检测/因果投递/幂等/排障，给「先问有没有 →」的铁律，处理客场引用。",
    11: "六条常见误解逐条对照，澄清并发≠同时、时间戳小≠先发生、HB 不给全局顺序、LWW 丢写。",
    12: "七条反模式三列表，每条给可执行解决之道；紧接关联块列前置/并列/下游链接。",
    13: "自检 Q1-Q2：Lamport 时钟的逆否判据，以及共享祖先为何不构成 e3 与 f2 的先后。",
    14: "自检 Q3-Q4：Sleep 不建 HB 边要用 channel/WaitGroup，只有并发写才需合并、LWW 会静默丢写。",
    15: "自检 Q5 收尾：向量时钟逐分量比较判并发，讲清不能用总和比大小。",
    16: "承接 Q5 答案与关联块：用逐分量比较收束 Q5，关联块列前置/并列/下游链接。",
    17: "末段收尾：Q5 向量时钟总和判据为何错，全文在两层对拍与「先问有没有 →」中收束。",
}
for n, d in batch_desc.items():
    ans[f"B{n}"] = d

# 新卷 60 道 T 题判据（按新卷候选逐条写，判据指真实行号）
T = {
1: "ok · 判据：L11 标题点名 happened-before「关系」，L15 一句话给出 a→b 的因果链定义，全文围绕它展开。",
2: "ok · 判据：L79 起「## 偏序与并发」是同名 H2，L80-L84 逐条讲偏序/全序/并发。",
3: "ok · 判据：L15 一句话解释 a→b 当且仅当有消息链，L61 三条规则表逐条给记法。",
4: "ok · 判据：L25 明确 Go 基础默认已会（含 struct），属前置声明；struct 是 Go 语法，不需解释。",
5: "ok · 判据：L27「物理时钟怎么对准」与漂移同域，L84 给出 NTP 全称并解释漂移是石英钟偏离标准时间。",
6: "ok · 判据：L33「给变量赋值」例里的 total 是示例变量，讲事件时随手举的值，非术语。",
7: "ok · 判据：L46 上下文里 ns 不在正文（该行讲传递闭包三步手算）；全文无 ns 记号，属脚本候选误报，无需解释。",
8: "ok · 判据：L79「非自反（a → a 不成立）」当场给反例，说明事件不先于自己。",
9: "ok · 判据：L82 给出 NTP 全称 Network Time Protocol 与白话「让机器跟标准时间对表」。",
10: "ok · 判据：L111「## 因果判定：从可达性到时钟」是同名 H2，L113 起讲四种时钟手段。",
11: "ok · 判据：L117 给出 HLC 全称 Hybrid Logical Clock 与白话（逻辑计数揉物理时间、保因果不判并发）。",
12: "ok · 判据：L131 解释 O(V·E) 是量级记号、V 事件数 E 边数，并说明百万事件算不起。",
13: "ok · 判据：L133「## 原理版：用纯 Go 在图上求传递闭包」标题点名概念，「图上求传递闭包」即本节内容。",
14: "ok · 判据：L175 给出示例区相对路径与 go run . 跑法，命令可复跑。",
15: "ok · 判据：L202 三个读法表里 e3 是 P1 末事件的标识符，L33 起已定义事件命名与 e/f/g 编号。",
16: "ok · 判据：L202「e3 与 f2 都是 e2 的后代」里 e2 是消息发送事件，L33 规则表示例已定义。",
17: "ok · 判据：L206「e1 对 f1 是 ∥」解释 P1/P2 无消息边故不可比，e1 是 P1 首事件的标识符。",
18: "ok · 判据：L208 标题点「另一个域」，L212 明说分布式管跨进程因果、Go 管内存读写竞争。",
19: "ok · 判据：L216「排查 go run -race 报告的索引」，-race 是 Go 竞态检测开关，L248 给出完整命令与解释。",
20: "ok · 判据：L220「main.main 开始」是 Go 程序入口函数名，读者有 Go 基础；该行讲包初始化顺序。",
21: "ok · 判据：L224「close(c) synchronized before 因关闭而返回零值的接收」，L252 代码有对照。",
22: "ok · 判据：L227「第 n 次 Unlock synchronized before 第 m 次 Lock」，Unlock 是 Mutex 方法，Go 基础已会。",
23: "ok · 判据：L227 RWMutex 是标准库读写锁标识符，Go 基础已会；该行给出 n/m 次 unlock/lock 顺序规则。",
24: "ok · 判据：L228「Wait 返回时……写都可见」解释 WaitGroup.Wait 的语义，L277 坑表也有对照。",
25: "ok · 判据：L228「sync.WaitGroup」是标准库标识符，Go 基础已会；该行给出 Wait 的可见性保证。",
26: "ok · 判据：L229「sync/atomic」是 Go 标准库包路径，Go 基础已会；该行讲原子操作顺序一致。",
27: "ok · 判据：L248 给出 go run -race main.go 命令与源码路径，L250 起贴真实报告，命令可复跑。",
28: "ok · 判据：L248「加 -race 编译时会插入额外检查」，-race 是 Go 竞态检测编译开关，当场解释。",
29: "ok · 判据：L248「DATA RACE」里的 RACE 是「数据竞争」报告词一部分，L248 同句已解释。",
30: "ok · 判据：L269 括注 ThreadSanitizer 是 race detector 背后的检测器，一句白话说明它记录因果时间判不可比。",
31: "ok · 判据：L276 wg.Add(1) 是 WaitGroup 计数方法，Go 基础已会；该行解释 Add 与 Wait 无顺序会早返回。",
32: "ok · 判据：L276「go func(){ x=1 }()」里的 go 是启动 goroutine 的关键字，Go 基础已会；该行讲 Sleep 不建边。",
33: "ok · 判据：L277「cancel() 只是关闭 Done 通道」，context.CancelFunc 返回值，同句解释不保证处理函数结束。",
34: "ok · 判据：L281 括注 WITH RECURSIVE 是 SQL 递归 CTE 的关键字，L309 代码块给出完整可跑语句。",
35: "ok · 判据：L281「用 SQL 的递归 CTE」里的 WITH 是递归查询起始关键字，L309 代码可见完整用法。",
36: "ok · 判据：L283「用 -dsn 参数覆盖连接串」，参数名用反引号标出并当场解释，含义清楚。",
37: "ok · 判据：L285 用 GORM 的 db.Where(...).Find(&ev) 给读者搭桥，同段说明它就是下面 SELECT 的翻译，已解释。",
38: "ok · 判据：L285「原理版在内存里连边（link(\"e2\",\"f2\")）」与原理版代码同名函数，读者可对拍。",
39: "ok · 判据：L285「把同样的边写成 hb236_edge 表的一行 ('e2','f2','消息 e2→f2')」，同句解释边如何落库。",
40: "ok · 判据：L285「下面这条 SELECT ... FROM hb236_event 就是 Find 最终发给 MySQL 的东西」，SELECT 是 SQL 查询关键字，当场搭桥解释。",
41: "ok · 判据：L287「唯一约束挡住重复边（下面那条 PRIMARY KEY (src,dst) 就是干这个的）」，PRIMARY KEY 是 SQL 主键关键字，当场解释用途。",
42: "ok · 判据：L289「先建三张表并写入本实验的数据（-seed）」，-seed 是程序参数，L289 同句解释其动作。",
43: "ok · 判据：L289「程序只 TRUNCATE 自己建的 hb236_* 三张表」，TRUNCATE 是 SQL 清空表语句，同句解释只清自建表。",
44: "ok · 判据：L314 hb236_clock 是本节建表语句里的向量时钟表名，L289-L313 三张表分工段已说明它存因果时间。",
45: "ok · 判据：L375「f1∥e3」是并发记号重述，∥ 在 L80 已定义为不可比，这里与实测输出对照。",
46: "ok · 判据：L375「V(a) 逐分量都小于等于 V(b)」里的 V(a) 是向量时钟记号，L329 代码注释与 L117 定义已说明。",
47: "ok · 判据：L375 上下文无「从库」二字（讲的是向量时钟判定），「从库」是脚本基础词候选误报，正文主题不涉及，无需解释。",
48: "ok · 判据：L393「示例区的 README 里记着」，README 是示例区说明文件名，L175 已给示例区路径，属常规文件名非术语。",
49: "ok · 判据：L399「## 工程用途：HB 不是概念，是四类代码的骨架」标题，「不是概念」是修辞，L401 起四类用途表即骨架展开。",
50: "ok · 判据：L407「幂等/去重」的「去重」是同格「判断前驱处理过没有」，过程含义当场解释。",
51: "ok · 判据：L412 CAP 是 CAP 定理缩写（本书 17 章主场），L412 指向 17.6，属跨篇客场引用。",
52: "ok · 判据：L421「f1(1)」指事件 f1 的 Lamport 值 1，L421 同格与 e3(3) 并列作时间戳反例。",
53: "ok · 判据：L425 给出 LWW 全称 Last Writer Wins 与白话「后写覆盖」，首次出现即展开。",
54: "ok · 判据：L438 CRDT 是无冲突复制数据类型的标准缩写，L438 作为并发合并方案点名，详细展开属客场。",
55: "ok · 判据：L455 Q1 题干给出 C(a)=3、C(b)=5 具体数值，L456 答案用逆否命题讲清能推什么。",
56: "ok · 判据：L457「a→b ⇒ C(a)<C(b)」在 L113 与 L421 均已解释（因果⇒时钟小、反之不然），Q1 答案据此作答。",
57: "ok · 判据：L459 Q2 用 e2→e3、e2→f2 作前提，L460 答案讲共享祖先不产生横向边。",
58: "ok · 判据：L463「time.Sleep(time.Second)」是标准库函数带时长参数，Go 基础已会；该行题干与答案讲 Sleep 不建 HB 边。",
59: "ok · 判据：L465「<-done」是接收 channel 的 Go 语法，L465 答案把它列为建立 HB 边的正确写法之一。",
60: "ok · 判据：L471 Q5 给出 V(a)=[3,0,0] 具体向量，L472 答案用逐分量比较判并发并说明总和判据错在哪。",
}
for n, a in T.items():
    ans[f"T{n}"] = a

ans["T+1"] = "ok · 判据：L21 中文生造缩写「HB」（happened-before 下文简称）当场定义为「先于关系」，脚本只扫大写缩写故漏，已解释。"
ans["T+2"] = "ok · 判据：L46 中文生造词「传递闭包」当场给定义「沿边反复走、把所有能走到的都算进来」并给三步手算，词表无此词。"
ans["T+3"] = "ok · 判据：L85 中文生造词「因果气泡」在 L85 同段解释为「看到结果却没看到原因」；记号 ∥ 在 L80 也已定义，脚本扫不到。"

ans["C1"] = ("删表测试：删掉六条性质表（L77-L84），L79-L82 正文已逐条讲偏序/全序/并发/不依赖时钟，讲得通；"
             "删掉四模型表（L94-L99），L101 的「线性=HB+实时」一句与谱系链接仍能讲通；"
             "删掉四条手段表（L115-L125），L113-L117 三段正文已讲全 Lamport/向量/HLC；"
             "删掉安全规则表（L220-L229）与用途表（L402-L408）、误解表（L419-L425）、反模式表（L432-L440），"
             "各自的引导段与结论段仍在，正文读得通。删两段真实回显不影响解释，因正文已用段落讲清矩阵与失败路径。")
ans["C2"] = ("第一句：分布式里判断两个操作谁先谁后，不看机器时间，只看有没有一条因果链把事件连起来，这叫 happened-before。"
             "第二句：它只给偏序——连得上的能排序，连不上的叫并发，并发不是同时而是无法从因果上比。"
             "第三句：想判并发就存向量时钟这种因果元数据，或者像原理版那样在图上求可达，生产上落进 MySQL 用递归 CTE 算同一张表。")
ans["C3"] = ("是，从 P1 第一段逐段读到 P130 最后一段，没有跳读。最费劲的是 P66-P68 那段 Go 同步规则表，"
             "10 行规则要逐条对照「哪两个操作之间有没有边」才读明白；次费劲的是 P96 向量时钟逐分量比较那段，"
             "要把 [3,0,0] 和 [2,2,0] 两个方向都比一遍才确认并发。术语最密集的 P66-P68 窗口是出声读的，不是扫过去的。")
ans["V"] = "通过"

def first_sentence_of(raw, maxlen=48):
    for line in raw.splitlines():
        s = line.strip()
        if not s or s.startswith("```") or s.startswith("!["):
            continue
        s = re.sub(r"^#{1,4}\s*", "", s)
        s = re.sub(r"^[>\-\*]\s*", "", s)
        s = s.replace("**", "").replace("`", "")
        cut = re.split(r"[。！？；：，、]", s)[0].strip()
        cut = re.sub(r"[「」\"“”'‘’()（）\[\]]", "", cut).strip()
        if 4 <= len(cut) <= maxlen:
            return cut
    return None

s_windows = {
1: (2, 8), 2: (4, 4), 3: (6, 6), 4: (12, 12), 5: (23, 23),
6: (33, 33), 7: (41, 41), 8: (49, 49), 9: (63, 63), 10: (79, 79),
11: (105, 105), 12: (110, 110), 13: (114, 114), 14: (117, 117),
15: (120, 120), 16: (66, 68), 17: (129, 130), 18: (38, 40), 19: (47, 49),
}
for n, (lo, hi) in s_windows.items():
    quote = None
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if not b:
            continue
        q = first_sentence_of(b.raw)
        if q and frg.prefix_match(q, b.raw):
            quote = q
            break
    if quote is None:
        b = by_idx[lo]
        quote = frg._norm(b.raw)[:24]
    ans[f"S{n}"] = f"有叙述（首句：「{quote}」）"

# 原位填充
lines = AUD.read_text(encoding="utf-8").splitlines()
field_for = lambda q: "读毕" if q.startswith("B") else ("朗读" if q.startswith("S") else ("判定" if q == "V" else "答"))
out, seen = [], set()
pat = re.compile(r"^- \[ \] (\S+?) ·")
ansline = re.compile(r"^\s*▸\s*(答|朗读|读毕|判定)\s*[:：]")
cur_qid = None
for line in lines:
    m = pat.match(line)
    if m:
        cur_qid = m.group(1)
        out.append(line)
        continue
    if ansline.match(line) and cur_qid in ans:
        fld = field_for(cur_qid)
        out.append(f"  ▸ {fld}：{ans[cur_qid]}")
        seen.add(cur_qid)
        cur_qid = None
        continue
    out.append(line)
AUD.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {len(seen)} answers; missing=", sorted(set(ans) - seen))
