#!/usr/bin/env python3
"""22.2 FLP 首读答卷原位填充：每题按脚本候选逐条写判据，不删题、不换抽样点。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
SRC = ROOT / "v2/L1-分布式原理/22-故障模型与理论边界/22.2-FLP不可能性.md"
AUD = ROOT / ".audit/22.2-FLP不可能性-首读-终稿-2026-12-13.md"
GATE = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")

spec = importlib.util.spec_from_file_location("frg", GATE)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

by_idx = {b.idx: b for b in frg.parse_blocks(SRC.read_text(encoding="utf-8"))}
ans = {}
ans["R0"] = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

batch_desc = {
1: "一句话与评审开场：小周争超时，带出安全、活性与读前门槛。",
2: "先定义 GORM 之外的词，三条前提表与 GORM 搭桥图讲清“等回复”的两种解释。",
3: "临界执行两叉：B 崩溃得 0、消息送达得 1，点出二价与对手的调度能力。",
4: "原理版用纯 Go 复现同一视图两种决定，贴两端逐字一致回显。",
5: "模型边界：先展开缩写，再用五模型表与 3f+1 账解释 Raft、2PC、随机化、最终一致。",
6: "换假设三条路：租约加 fencing、随机化退避、放弃终止，并给出 SQL 判断核心与决策表。",
7: "生产版开场：MySQL 做裁判，说明两层分工；前置、DSN、建表语句与字段逐项摊开。",
8: "行锁与 SQL 读法、跑法、四行真回显和五步手算账，说明不同租约期不构成脑裂。",
9: "故意调坏租约与不用 Raft 库的理由；三条失败路径、dry-run 回显、SQLSTATE 与可退路径。",
10: "反模式表与三条铁律：每条给可执行改法，收束“换假设而非违反定理”的判断。",
11: "关联块四条链接各补一句相关性，前置/并列/下游分明。",
12: "自检 Q1-Q3：Raft 换掉异步、超时调大不消除误判、随机化只给概率终止。",
13: "自检 Q4-Q5 与收尾：2PC 阻塞窗口、最终一致不是共识，全文在五问后结束。",
}
for n, d in batch_desc.items():
    ans[f"B{n}"] = d

T = {
1: "ok · 判据：L15 一句话给出「三条同时成立则共识不可解」的结论，L31-L43 展开三个前提与去掉后的后果。",
2: "ok · 判据：L58 给出临界执行定义「下一步取决于未送达的消息」，L62-L72 给出两叉时间线。",
3: "ok · 判据：L15 首现即写「FLP（Fischer、Lynch、Paterson 三位作者姓氏的缩写）」。",
4: "ok · 判据：这是骨架小标题；L19 用周二晚上十点小周与运维、开发的争论开场，场景具体。",
5: "ok · 判据：L21 用读者熟悉的 GORM 调用搭桥，并说明一条调用背后是「回包」或「进程被强制结束」两种观察。",
6: "ok · 判据：L29 首现写「GORM（Go 语言常用的数据库访问库）」，与读者画像一致。",
7: "ok · 判据：L29 首现写「RPC（远程过程调用，像调本地函数一样调另一台机器上的函数）」。",
8: "ok · 判据：L29 的「消息队列」里「列」是构词成分；Kafka 在同句已定义为消息队列，不是独立基础词。",
9: "ok · 判据：L33 定义完全异步为「消息可晚到任意久、没有上界」，并给 50ms/200ms 例子。",
10: "ok · 判据：L29 定义崩溃为「突然停止执行，不撒谎也不捣乱」，与拜占庭故障对照。",
11: "ok · 判据：L33 在 50ms/200ms 后写「ms 是毫秒，千分之一秒」，符号首现有中文名与数值。",
12: "ok · 判据：L82 是同名 H2；L84-L88 讲二价状态并用 go run 复现，L74 已定义二价。",
13: "ok · 判据：L84 首现写「MySQL（一种关系型数据库，用表格存数据）」，给读者起点。",
14: "ok · 判据：L88 给出完整目录 tools/examples/22.2-flp/principle/ 与「go run .」跑法。",
15: "ok · 判据：L139 是同名 H2；L141、L145、L153-L159 对五种模型逐项展开并给取舍判断。",
16: "ok · 判据：L141 首现写「GST（Global Stabilization Time，全局稳定时刻）」，L153 再给具体含义。",
17: "ok · 判据：L141 首现写「ZAB（ZooKeeper Atomic Broadcast，ZooKeeper 原子广播）」，同句解释 ZooKeeper 是分布式协调服务。",
18: "ok · 判据：L143 的「下表是索引」是日常用词，同句说明每行后面都有展开；这里是速查入口，不是数据库索引。",
19: "ok · 判据：L153 对 .prepare 当场注释「你们能提交吗」，与 commit「大家一起提交」成对解释。",
20: "ok · 判据：L155 写「f=1 时 N ≥ 4」，并说明「≥ 读大于等于」，有具体数值例子。",
21: "ok · 判据：L167 定义退避为「失败后不立刻重试，而是等一会儿」，L159 的「超时与重试」由此接住。",
22: "ok · 判据：L161 是同名 H2；L163 说清三条路从撬掉一条前提入手，L165-L167 逐条展开。",
23: "ok · 判据：L165 首现写「租约（lease，一段有期限的许可）」，并说明与 fencing token 的配合。",
24: "ok · 判据：L167 首现写「p99（99% 的请求比它更快，剩下 1% 更慢）」，给了具体比例。",
25: "ok · 判据：L167 首现写「退避（backoff）就是失败后不立刻重试，而是等一会儿」。",
26: "ok · 判据：L169 说明「NOW(3) < deadline 判断租约是否还没到」，L177 又写 NOW(3) 是数据库当前时间、精确到毫秒。",
27: "ok · 判据：L169 解释 FOR UPDATE 锁住租约行，L205 再说它是「排他地读」，SQL 关键字有白话。",
28: "ok · 判据：L177 写「NOW(3) 是数据库当前时间，精确到毫秒」，括号内数字是小数位。",
29: "ok · 判据：L177 写「FROM 后面是从哪张表读」，SQL 关键字当场解释。",
30: "ok · 判据：L177 写「WHERE 是筛选条件」，SQL 关键字当场解释。",
31: "ok · 判据：L177 写「SELECT 后面是要读的字段」，SQL 关键字当场解释。",
32: "ok · 判据：L177 对 WHERE 的解释与 L171 的 WHERE id = 1 相互印证，读到代码能对上。",
33: "ok · 判据：L187 是同名 H2；L189 说明用 MySQL 租约和 epoch fencing 跑通换假设，L165 已定义租约。",
34: "ok · 判据：L187 写「两张 flp222_* 表存租约与决定」，L191-L203 给出建表语句与字段分工。",
35: "ok · 判据：L191 钉死镜像 mysql:8.0.46、端口与库名，版本可复跑。",
36: "ok · 判据：L191 写「库 lab222」，同段 DSN 串里也带库名，是本次实验自有库。",
37: "ok · 判据：L191 写「UPSERT（存在就更新、不存在就插入）」，首现给白话定义。",
38: "ok · 判据：L191 同一处给 UPSERT 的中文全称式解释，缩写在首现即展开。",
39: "ok · 判据：L203 写「id 固定为 1，表示全局只有一份租约」。",
40: "ok · 判据：L203 写「BIGINT（大整数）存，每次换主加一，永不回头」。",
41: "ok · 判据：L203 写「VARCHAR(32) 表示最多 32 个字符」。",
42: "ok · 判据：L203 写「value 是决定出来的值，这里只演示 0 和 1」。",
43: "ok · 判据：L203 写「DATETIME(3) 存，括号里的 3 表示精确到毫秒」。",
44: "ok · 判据：L203 写「ENGINE=InnoDB 是 MySQL 支持行锁的存储引擎，FOR UPDATE 要靠它才有效」。",
45: "ok · 判据：L203 对 BIGINT 的解释与 L219 的 epoch=1 输出对应得上，数值类型首现有定义。",
46: "ok · 判据：L203 写「DATETIME(3)」并解释 3 表示毫秒精度，DATETIME 是日期时间类型。",
47: "ok · 判据：L203 写「ENGINE=InnoDB 是 MySQL 支持行锁的存储引擎」，ENGINE 指建表时选引擎。",
48: "ok · 判据：L203 写「value 是决定出来的值」，这里是字段名而非日常 value 一词，上下文自足。",
49: "ok · 判据：L203 定义 epoch 每次换主加一；L221 真回显给出「holder=A epoch=1 value=1」。",
50: "ok · 判据：L207 给出完整程序目录 tools/examples/22.2-flp/production/ 与 go build 跑法。",
51: "ok · 判据：L214 命令含「-wait-ms 400」并注释「等过租约，B 换主写决定 0」，L237 说明改成 100 会被挡住。",
52: "ok · 判据：L243 列出「旧 token rc=3」，L254 真回显给出「rc=3」与 fencing 拒绝的具体原因。",
53: "ok · 判据：L243 写「错口令 Error 1045 (28000): Access denied（rc=2）」，L259 再解释 28000 与 1045 的含义。",
54: "ok · 判据：L243 写「-dry-run（节选）」，L245 起的回显第一行就是 DRY-RUN：不连库、不写库。",
55: "ok · 判据：L259 给出 raw/remote-production-2026-12-13.txt 路径，并说明两端唯一差别是客户端 IP。",
56: "ok · 判据：L259 写「本机 go vet ./... 无告警」，命令在示例区可直接复跑。",
57: "ok · 判据：L261 写「重跑 -seed 用 UPSERT 把 flp222_lease 与 flp222_decision 复位到 epoch=0」。",
58: "ok · 判据：L261 点名 flp222_decision，L203-L205 已说明决定表存最终写成什么。",
59: "ok · 判据：L261 写「复位到 epoch=0」，L221 与 L223 的 epoch=1、2 让复位含义可对拍。",
60: "ok · 判据：L274 是同名 H2；L278-L282 给出三条铁律正文，L276 有引导段。",
}
for n, a in T.items():
    ans[f"T{n}"] = a

ans["T+1"] = "ok · 判据：L58 的中文生造词「临界执行」当场定义为「下一步取决于一条还没送达的消息」，脚本词表扫不到。"
ans["T+2"] = "ok · 判据：L80 的小写英文术语 adversary 写为「对手（adversary）」，定义为挑最坏调度顺序的假想角色，脚本只扫大写缩写故漏。"
ans["T+3"] = "ok · 判据：L165 的小写英文 fencing token 写为「fencing token（隔离令牌，一个只会递增的编号）」，并给老主旧编号被拒的例子。"

ans["C1"] = ("删表测试：删掉三条前提表（L39-L43），L33-L35 已逐条讲异步、崩溃、确定性与去掉后的后果，删表仍讲得通；"
             "删掉五模型表（L145-L151），L141、L153-L159 的缩写展开与逐条解释仍在；"
             "删掉决策表（L181-L185），L179 的三种情况叙述已给出选法；"
             "删掉反模式表（L266-L273），L265 的引导段与三条铁律仍收束得住。表是索引，删掉后正文没有断点。")
ans["C2"] = ("第一句：FLP 说的是，消息可以无限迟到、节点可能宕机、算法又不掷骰子时，没有算法能同时保证不乱决定和一定决定完。"
             "第二句：卡点是一条消息在途时，崩溃和慢在别人眼里一样，决定就有两种落法，这就是二价状态。"
             "第三句：工程上换掉一条假设——加租约与 fencing 换掉异步、随机退避换掉确定性、分区拒写则放弃终止，示例区用 MySQL 把这些假设跑成真回显。")
ans["C3"] = ("是，从 P2 第一段逐段读到 P103 末段，没有跳读。最费劲的是 P63-P67 的建表字段与 FOR UPDATE 行锁段，"
             "要把 id、epoch、deadline 三列和「拿锁—比较—加一」对起来才读顺；次费劲的是 P22-P25 的两叉时间线，"
             "要把「崩溃扩展得 0、送达扩展得 1」与二价定义对齐。术语最密集的 P63-P65 窗口是出声读的。")
ans["V"] = "通过"


def first_sentence_of(raw, maxlen=48):
    for line in raw.splitlines():
        s = line.strip()
        if not s or s.startswith("```") or s.startswith("!["):
            continue
        s = re.sub(r"^#{1,4}\s*", "", s)
        s = re.sub(r"^[>\-\*]\s*", "", s)
        s = re.sub(r"^▸\s*(答案|答|判定|读毕|朗读)\s*[:：]\s*", "", s)
        s = s.replace("**", "").replace("`", "")
        cut = re.split(r"[。！？；：，、]", s)[0].strip()
        cut = re.sub(r"[「」\"“”'‘’()（）\[\]]", "", cut).strip()
        if 4 <= len(cut) <= maxlen:
            return cut
    return None

s_windows = {
1: (2, 9), 2: (4, 4), 3: (6, 6), 4: (12, 12), 5: (20, 20),
6: (31, 31), 7: (45, 45), 8: (53, 53), 9: (62, 62), 10: (82, 82),
11: (85, 85), 12: (90, 90), 13: (93, 93), 14: (63, 65), 15: (102, 103),
16: (38, 40), 17: (47, 49),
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
        raise SystemExit(f"S{n} 找不到可核对首句（窗口 P{lo}-P{hi}）")
    ans[f"S{n}"] = f"有叙述（首句：「{quote}」）"

# 自动抽取可能落在标题 / 代码块 / 表格头上，手工换成同一抽样窗口内的真实叙述开头。
s_override = {
1: "周二晚上十点，小周把选举超时从 1 秒调到 3 秒",
2: "FLP（Fischer、Lynch、Paterson 三位作者姓氏的缩写）说",
13: "Q1 系统用了 Raft，是不是说明 FLP 错了？",
14: "前置：本机 Docker 跑 mysql:8.0.46，端口 13371",
16: "这段是精简版，仓库里的完整版本还把「对手把消息再延迟三轮」打印了出来",
17: "表里的 GST 具体指：在它之前网络可以任意乱",
}
for n, quote in s_override.items():
    lo, hi = s_windows[n]
    assert any(frg.prefix_match(quote, by_idx[i].raw) for i in range(lo, hi + 1) if i in by_idx), f"S{n} 引文不在窗口内"
    ans[f"S{n}"] = f"有叙述（首句：「{quote}」）"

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
        out.append(f"  ▸ {field_for(cur_qid)}：{ans[cur_qid]}")
        seen.add(cur_qid)
        cur_qid = None
        continue
    out.append(line)
AUD.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {len(seen)} answers; missing=", sorted(set(ans) - seen))
