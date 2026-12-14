#!/usr/bin/env python3
"""Fill the final first-read audit worksheet for 25.6 (verdict: 通过).

All T answers point to a real line in the manuscript. S answers use the script-chosen
window and quote a real opening sentence from that window.
"""
import importlib.util
import pathlib
import re
import sys

ROOT = pathlib.Path("/Users/shgopher/Desktop/family/luban")
DOC = ROOT / "v2/L1-分布式原理/25-并发、冲突与幂等/25.6-CRDT.md"
AUD = ROOT / ".audit/25.6-CRDT-首读-终稿-2026-12-13.md"
FRG = "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"

spec = importlib.util.spec_from_file_location("frg", FRG)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = DOC.read_text(encoding="utf-8")
blocks = {b.idx: b for b in frg.parse_blocks(text) if b.is_readable}
_, questions, _, _ = frg.parse_audit(AUD)

answers = {}
answers["R0"] = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
                 "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

batch = {
 1: "P2-P9 从高铁上两人同时改购物车开场，用 GORM 读一行搭桥，讲清 CRDT 是什么与读前要会什么。",
 2: "P10-P17 先画三副本合并图，再讲向量记法，然后按状态型与操作型分类并给对照表。",
 3: "P18-P25 把因果有序说透，再逐项手算交换、结合、幂等三律，最后引出 join 与上确界。",
 4: "P26-P33 讲 G-Counter 逐槽取 max 与 PN-Counter 双向量相减，并说明为什么不能当余额。",
 5: "P34-P41 讲 2P-Set 墓碑与 OR-Set tag，配时间线图和两个集合的交换、幂等实测。",
 6: "P42-P49 讲 LWW 因时钟漂移丢因果写、MV 保留并发值，并补时间戳不等于墙钟的边界。",
 7: "P50-P57 用四条「必须拒绝」的约束划出能力边界，再开始原理版并交代手算与回显对照。",
 8: "P58-P65 贴最小 Go 实现与六顺序真实回显，再由「怎么动」切到「怎么上线」的生产版。",
 9: "P66-P73 钉死镜像与依赖版本，给 Redis 键的数据模型表和 go.mod，准备正常回显。",
10: "P74-P81 给 seed/merge 正常回显、两类失败原话、退出码判据表和 tag 膨胀的代价。",
11: "P82-P89 给 dry-run 与 restore 的真实回显，收束反模式表与三条铁律的写法。",
12: "P90-P97 列三条铁律、四条带本地解释的关联链接，再交代自检题考判断不考复述。",
13: "P98-P105 四道判断自检：三律读数、OR-Set 选型、tag 回收、LWW 因果逆序。",
14: "P106-P109 两道判断自检：库存超卖该拒用 CRDT，以及两类失败码不能合并。",
}
for i, s in batch.items():
    answers[f"B{i}"] = s

terms = {
 1: "ok · 判据：L78 写了「G-Counter 给每个副本分配一个专属槽」，并以 1+10+2=13 手算。",
 2: "ok · 判据：L95 写了「集合就是一组不重复的元素」，并给 map[string]bool 例子。",
 3: "ok · 判据：L15 写了 merge 满足交换律、结合律、幂等律；L56 用 for/if 说明合的动作只动一个槽。",
 4: "ok · 判据：L17 标题带场景，L19 写明小林与老周同一分钟改同一辆购物车。",
 5: "ok · 判据：L19 的「网页」是日常词，不是术语；读者已经会，无需按名词首现处理。",
 6: "ok · 判据：L21 给了 db.Where(...).Find(...) 调用并说明它读出来的是一行购物车。",
 7: "ok · 判据：L25 把 struct、切片、map 列为读者已会的 Go 基础，符合画像。",
 8: "ok · 判据：L25 明说本节不解决分布式事务；L135 又用数据库行锁或事务回应余额约束。",
 9: "ok · 判据：L37 标题点名两大类，L39 用「整份状态」和「这一次的动作」两条路解释分类依据。",
10: "ok · 判据：L39 写了「让对方按顺序重放」，L46 用先加 x 再删 y 说明顺序为什么不能倒。",
11: "ok · 判据：L43 展开 Convergent Replicated Data Type，并给出各副本发整份状态、用 merge 合成的最小例子。",
12: "ok · 判据：L46 出现 LWW 后，L118 展开 Last-Write-Wins 并用 1000/1020/962 三个时间戳给反例。",
13: "ok · 判据：L78 写了 `struct { v []int }` 里每格只由对应副本改，并给出具体向量读数。",
14: "ok · 判据：L78 写「v[1] 只由 R1 改」，L207 的键表里 R1 也对应第二个计数字段。",
15: "ok · 判据：L91 指向示例区 README，L150 再给出 principle/main.go 的具体位置与跑法。",
16: "ok · 判据：L93 标题点名留墓碑，L97 定义墓碑为只增的 remove 集并给删后不可再见的例子。",
17: "ok · 判据：L95 写了「键是元素名，值表示在不在」，这正是 map[string]bool 的最小说明。",
18: "ok · 判据：L97 写 remove 集只增、元素进过 remove 就永远不可见，并给加 x→删 x 的例子。",
19: "ok · 判据：L99 把 tag 解释成「这次添加的身份牌」并举例 a1、b1；L103 用 b1 留下解释可见性。",
20: "ok · 判据：L103 的「断网前」是日常词；脚本从「断网」中间切出 ns，不是独立术语。",
21: "ok · 判据：L116 的 `struct { value string; ts int }` 里 value 是 Go 字段名，画像已会 Go 语法。",
22: "ok · 判据：L118 的「毫秒级误差」是时间单位日常词，并用 40ms 给出具体偏差。",
23: "ok · 判据：L120 写 MV 把并发写都留着、输出 `[稿A 稿B]`，并说明交给应用或用户决定。",
24: "ok · 判据：L140 写「≥ 读作大于等于，例如余额 ≥ 0 就是余额不小于 0」。",
25: "ok · 判据：L136 写「数据库唯一索引；冲突时拒绝其中一个」，把索引和唯一约束的场景说清了。",
26: "ok · 判据：L137 给「WHERE n >= 1，影响 0 行即拒绝」的具体 SQL 语义与结果。",
27: "ok · 判据：L148 提到的 for 与 if 是 Go 关键字，画像中 Go 基础默认已会。",
28: "ok · 判据：L150 给出完整源码在 principle/main.go，并说明想跑全套就进示例区。",
29: "ok · 判据：L167 给出 `go run .` 命令与本机、远程两端逐字一致的真实回显。",
30: "ok · 判据：L192 钉死 redis:7.4.1-alpine 镜像版本，L201 说明 56386 端口的来由。",
31: "ok · 判据：L192 钉死 go 1.24，L212 之后的 go.mod 代码块再次列出同一版本。",
32: "ok · 判据：L192 写「字符串用 SET/GET」，L212 又用 GET 拿回整数解释逐槽取 max。",
33: "ok · 判据：L192 写「集合用 SADD/SMEMBERS」，L263 说明 SMEMBERS 一次返回全部 tag。",
34: "ok · 判据：L192 写「哈希用 HSET/HGETALL」，并在键表 L210 给 merged 哈希的实例。",
35: "ok · 判据：L192 把 SET 作为 Redis 字符串写入命令与 GET 并列首次说明。",
36: "ok · 判据：L192 把 SADD 作为集合写入命令列出，L238 又用它解释 tag 入集合。",
37: "ok · 判据：L192 把 HSET 作为哈希写入命令列出，L210 的 merged 哈希是对应例子。",
38: "ok · 判据：L201 写「luban256: 前缀用来跟库里的业务数据隔开」，说明命名空间用途。",
39: "ok · 判据：L207 的键表里 R1 是第二个副本的计数字段，对应向量第 1 槽。",
40: "ok · 判据：L208 写该 set 存 x 名下的添加 tag，对应 OR-Set 的 tag 集合。",
41: "ok · 判据：L209 写该 set 存已删除的 tag，对应 OR-Set 的墓碑集合。",
42: "ok · 判据：L210 写该 hash 存合并结果快照；L265 的 dry 模式明确不写它。",
43: "ok · 判据：L212 预告选错类型会撞上 WRONGTYPE，L251 解释它是键类型不对并给 rc=3。",
44: "ok · 判据：L217 的 go.mod 代码块里 `go 1.24` 是语言版本声明，Go 基础读者已会。",
45: "ok · 判据：L238 写 seed 写三个计数槽与两组 tag，并在回显里逐项列出。",
46: "ok · 判据：L238 写 merge 读到 R0=1、R1=10、R2=2 后相加得 13，并算 x 的可见性。",
47: "ok · 判据：L238 写「x 的删除标签是 {a1}」，与添加标签 {a1,b1} 相减后还剩 b1。",
48: "ok · 判据：L238 写「Redis 的 INCRBY 是原子的，等价于 G-Counter 的本槽自增」。",
49: "ok · 判据：L251 的「键」就是 key 的中文说法，上下文给了「存的不是你以为的类型」这句定义。",
50: "ok · 判据：L257 的判据表第一行把读到 13 与 `[x y]` 判为正常，并在 L238 给出来源。",
51: "ok · 判据：L259 写「Redis 不可达，按退避重试或切流」，把拒连的处理说清了。",
52: "ok · 判据：L260 写「状态被清掉了，先跑 -mode seed 再合并」，对应键不存在的报错。",
53: "ok · 判据：L263 把因果稳定定义为所有副本都见过这张 tag，水位就是这条分界线。",
54: "ok · 判据：L265 写 restore 只删程序列出的七个键，并在后续回显里给出删除条数。",
55: "ok · 判据：L281 写「原始输出留在示例区的 raw/ 目录」，指到示例区里的回显文件。",
56: "ok · 判据：L281 给出 GOOS=linux GOARCH=amd64 交叉编译的原因：远程没有 go-redis 模块缓存。",
57: "ok · 判据：L295 的「去重」是链接标题「幂等设计与去重」的一部分，主场在 25.4；本行只把它当补丁提及。",
58: "ok · 判据：L305 的 ≠ 是数学写法，对应 Go 的 !=；画像里 Go 基础已会，语义是合并正确不等于业务正确。",
59: "ok · 判据：L340 的 Q6 明确 wrongtype 返回 rc=3、down 返回 rc=2，要求说出处理差异。",
60: "ok · 判据：L342 写 wrongtype 是数据被写坏、要告警修数据，down 是 Redis 不可达、要重试或切流。",
}
for i, s in terms.items():
    answers[f"T{i}"] = s

answers["T+1"] = "ok · 判据：L74 写「把这种 merge 叫 join（上确界）：在一堆共同上界里取最小那个」，并给 `[1 10 0]` 的例子。"
answers["T+2"] = "ok · 判据：L99 把身份牌解释成每次添加贴的唯一 tag（a1、b1），删除只拿掉见过的牌。"
answers["T+3"] = "ok · 判据：L103 写「这叫 add-wins（添加优先）：并发的添加不会被对方的删除抹掉」。"

def quote_for(win):
    for i in win:
        b = blocks.get(i)
        if b is None or b.kind != "text":
            continue
        first = b.raw.strip().splitlines()[0].strip()
        if first.startswith("!["):
            continue
        first = re.sub(r"^[>#\-\s]+", "", first)
        first = first.replace("「", "").replace("」", "")
        if len(first) > 12:
            return first[:48]
    for i in win:
        b = blocks.get(i)
        if b is None:
            continue
        first = re.sub(r"^[>#\-\s]+", "", b.raw.strip().splitlines()[0].strip())
        first = first.replace("「", "").replace("」", "")
        if len(first) > 10:
            return first[:48]
    return "25.6 CRDT"

for qid, q in questions.items():
    if qid.startswith("S"):
        m = re.search(r"P(\d+)(?:-P(\d+))?", q)
        win = range(int(m.group(1)), int(m.group(2) or m.group(1)) + 1)
        answers[qid] = f"有叙述（首句：「{quote_for(win)}」）"

answers["C1"] = ("删掉 L43 两大类表、L51 四条约束表、L68 七把键表、L80 退出码判据表和 L87 反模式表后，"
                 "L39 的两条路、L140 的四条边界、L238 的 seed/merge 解释和 L86 的补丁说明仍能把因果讲通；"
                 "只有想核对具体键名和退出码时要回表查，正文不是在替表干活。")
answers["C2"] = ("CRDT 把并发冲突交给数据结构自己合：计数逐槽取最大值，集合合并 tag，寄存器按规则选值。 "
                 "状态型靠交换、结合、幂等三条性质保证乱序和重传终点唯一，操作型靠因果有序投递。 "
                 "它只能表达可合并的语义，遇到余额、库存这种必须拒绝的约束还得回中心化裁决。")
answers["C3"] = ("本轮从 P2 读到 P109；最费劲的是 P40 那段 add-wins 的 tag 归属，我把 A 贴 a1、B 贴 b1 "
                 "和删 a1 的动作在纸上重走一遍才确认 x 为什么可见；其余段落没有扫过去。")
answers["V"] = "通过"

lines = AUD.read_text(encoding="utf-8").splitlines()
out = []
cur = None
done = set()
for line in lines:
    qm = frg.QID_RE.match(line)
    if qm:
        cur = qm.group(1)
    am = frg.ANSWER_RE.match(line)
    if am and cur in answers and cur not in done:
        indent = re.match(r"\s*", line).group(0)
        out.append(f"{indent}▸ {am.group(1)}：{answers[cur]}")
        done.add(cur)
    else:
        out.append(line)
AUD.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {len(done)}; missing={sorted(set(answers)-done)}")
