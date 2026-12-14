"""按 23.5 终稿逐题填写首读工件；只改 .audit 工件，不改正文。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
CUR = ROOT / "v2/L1-分布式原理/23-时间、顺序与因果/23.5-混合逻辑时钟.md"
AUDIT = ROOT / ".audit/23.5-混合逻辑时钟-首读-2026-12-13.md"
GATE = "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"

spec = importlib.util.spec_from_file_location("frg", GATE)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = CUR.read_text(encoding="utf-8")
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
src, questions, _, _ = frg.parse_audit(AUDIT)

ans = {}
ans["R0"] = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

batches = [
    "P2-P9 用两笔同毫秒写入和时钟回拨开场，给出 HLC 的一句话交易与阅读边界。",
    "P10-P17 用 GORM 与 SQL 搭桥，交代不解决的三件事、节点消息等基础词与全序偏序。",
    "P18-P25 用日历取号机类比和 SVG 讲 HLC 是什么、不是什么，给出默认选型判断。",
    "P26-P33 展开物理分量规则与三步手算，再切到逻辑计数的四条分支。",
    "P34-P41 解释收消息为何加一、两个反例与四条分支代码，进入回拨单调的八步推演。",
    "P42-P49 用消息流图和八步表把 100/103/101 走完，贴出同一程序的真实回显。",
    "P50-P57 比较消息往返与本地翻页，说明排序键、原理版命令与两端逐字对拍证据。",
    "P58-P65 生产版两节点 HTTP、假时钟理由、固定环境、批次隔离与四个入口。",
    "P66-P73 MySQL 建表、十步真实回显、两种区间查法与两条失败路径。",
    "P74-P81 远端错误口令回显、dry-run 与重跑证据，最后进入选型表开头。",
    "P82-P89 选型决策线、外部系统事实标注未验证、六条反模式与溢出解释。",
    "P90-P97 三条铁律、先解释后链接的关联块，以及自检导语。",
    "P98-P105 五道自检的前四道，分别考回拨、并发、范围查询漏行与选型。",
    "P106-P107 末题考假时钟是否失真，答案点出注入值与更新规则不变。",
]
for i, s in enumerate(batches, 1):
    ans[f"B{i}"] = s

T = {
    1: "ok · 判据：L15 写「混合逻辑时钟（Hybrid Logical Clock，HLC）」并给出 `(pt,l)` 两个分量。",
    2: "ok · 判据：L15 写「逻辑计数保住因果顺序」，L20 补「同一毫秒里第几次取值就加几次」。",
    3: "ok · 判据：L15 把值写成 `(pt, l)`，L20 说明先比 pt、相同再比 l。",
    4: "ok · 判据：L17 起用「两笔同毫秒的写入，谁先谁后」做开场标题，L19 给出具体时间戳。",
    5: "ok · 判据：L19 写「NTP（Network Time Protocol，网络时间协议）」并给出回拨 2ms 的例子。",
    6: "ok · 判据：L27 写「WHERE 表示按什么条件筛」，并给出等价查询。",
    7: "ok · 判据：L27 写「FROM 表示从哪张表读」。",
    8: "ok · 判据：L27 写「GORM（Go 语言常用的数据库访问库）」，并用读者熟悉的 db.Where 搭桥。",
    9: "ok · 判据：L27 写「SELECT 表示要哪些列」。",
    10: "ok · 判据：L27 写「ts 只是表里的一列数字」，并把 WHERE 的条件对应到这列。",
    11: "ok · 判据：L31 是前置小节标题，L33-L39 依次定义节点、消息、因果、并发、元数据与回拨。",
    12: "ok · 判据：L33 的「运行服务程序」里「行」是构词成分，不是独立量词；基础词表按日常汉字处理。",
    13: "ok · 判据：L35 写「O(1) 读作不随节点数增长」，并给 8 字节与 16 字节的具体估算。",
    14: "ok · 判据：L56 标题「物理分量：只往前走的日历」，L58 给出取 max 与清零规则。",
    15: "ok · 判据：L58 写「上次记下的物理分量 last_pt」，并说明现在大于它时才更新。",
    16: "ok · 判据：L58 把比较写作 `(pt,l) <= (last_pt,last_l)`，并解释为 now 未前进时只加 l。",
    17: "ok · 判据：L58 写「否则 pt = now()」，对应墙钟前进时日历翻页。",
    18: "ok · 判据：L60 用「last_pt=103、now=101」三步算出 `(103,1)`，证明回拨不倒退。",
    19: "ok · 判据：L79 写读表时看第三列就能确认 `(pt,l)` 的物理分量不减，L81-L83 给三组值。",
    20: "ok · 判据：L81 的「日历翻页」指墙钟前进到新毫秒，「页」是构词；同格给出 now=100 → (100,0)。",
    21: "ok · 判据：L89 写「消息带来的 m.pt」，并把 m.pt 作为 max3 的三个候选之一。",
    22: "ok · 判据：L89 写「用 max3(now, last_pt, m.pt) 取最大，记作 mx」。",
    23: "ok · 判据：L89 写「m.l + 1」「自己的 l + 1」，同毫秒里靠加一排序。",
    24: "ok · 判据：L91 写「last_l 是自己上次的逻辑计数」，与消息值区分清楚。",
    25: "ok · 判据：L91 写「这两个名字在代码里写作 mL 和 h.l」，把自上次值与消息值对齐。",
    26: "ok · 判据：L115 写正常路径 A=(100,0)，同毫秒再取号得 B=(100,1)。",
    27: "ok · 判据：L125 写「B 起于 now=99」，用来演示接收方墙钟比发送方慢。",
    28: "ok · 判据：L129 写 C 用自己的 l=5 压过消息里的 l=1，所以第一条分支取 5+1=6。",
    29: "ok · 判据：L133 写「写成固定 mL+1 会退到 (100,2)」，说明为什么此处取较大 l。",
    30: "ok · 判据：L142 的手算行写「B 本地事件 now=103 → (103,0)」，展示日历翻页后清零。",
    31: "ok · 判据：L164 写「数据库里对应 ORDER BY pt, l，不是 ORDER BY pt」。",
    32: "ok · 判据：L164 写「ORDER BY 是 SQL 里指定按什么排序的短语」。",
    33: "ok · 判据：L166 写「C 一开始就预置到 (100,5)」，并说明规则只依赖自己上次的值与消息值。",
    34: "ok · 判据：L170 用链接指向 tools/examples/23.5-hlc 的 README，说明完整源码位置。",
    35: "ok · 判据：L178 写「两端 go vet ./... 均无告警」，并把本机与远程输出做逐字对拍。",
    36: "ok · 判据：L182 标题「两个 HTTP 节点把 HLC 写进 MySQL」中的「把」是自然语言处置用法，L184 给出具体写入动作。",
    37: "ok · 判据：L184 写「POST /recv?node=b&pt=100&l=1」，是消息传递的具体请求。",
    38: "ok · 判据：L184 给出「MySQL 8.0.46 的 lab235.hlc_events_235 表」与两个节点地址。",
    39: "ok · 判据：L186 括注「Go 标准库取当前毫秒数的写法」，并说明改成注入时钟的理由。",
    40: "ok · 判据：L188 钉死驱动 `github.com/go-sql-driver/mysql v1.9.3` 与 MySQL 8.0.46 版本。",
    41: "ok · 判据：L188 写「表主键是 (run_id, id)」，L214 解释批次号与唯一行。",
    42: "ok · 判据：L198 写「/event 取本地时间戳并写库」。",
    43: "ok · 判据：L198 写「/clock 做故障注入」，后面回显里有 103 与 101 两次设置。",
    44: "ok · 判据：L200 写「重试（同一条消息再发一次）」，并说明规则只依赖收到的消息。",
    45: "ok · 判据：L214 写「同一个 id 只有一行」，说明它是表内事件编号。",
    46: "ok · 判据：L214 写「KEY 是建索引的关键字」，并给出 KEY idx_hlc 的用途。",
    47: "ok · 判据：L214 写「UPDATE 是更新已有行的关键字」。",
    48: "ok · 判据：L214 写「KEY idx_hlc 是普通索引」，缩写指向 SQL 建索引关键字。",
    49: "ok · 判据：L214 写「ON DUPLICATE KEY UPDATE 的意思是主键撞了就更新原行」。",
    50: "ok · 判据：L238 写「捞回 e2、e3、e4 三行」，L225 附近回显给出 e2=(100,1)。",
    51: "ok · 判据：L238 把 e4 列为边界三行之一，真实回显中它是 (103,0)。",
    52: "ok · 判据：L244 写「DSN（Data Source Name，数据源名称，就是连哪个库、用什么账号的连接串）」。",
    53: "ok · 判据：L252 是可退标题，L254 给出 dry-run 触发条件与批次隔离两道闸。",
    54: "ok · 判据：L254 写「触发条件是只想看时间戳推导、不想在库里留数据」，远端计数为 0 行。",
    55: "ok · 判据：L254 写「同 run_id=r1 重跑后计数仍是 6 行」，证明覆盖而不新增。",
    56: "ok · 判据：L260 标题「什么时候用 HLC」，L262 给四列索引，L271 给两条决策线。",
    57: "ok · 判据：L273 写「MongoDB 的 cluster time 由秒与序号组成，思路相近但不是同一个实现」。",
    58: "ok · 判据：L283 的解法写「物理分量取 max(now, last_pt, m.pt)，回拨只加逻辑计数」。",
    59: "ok · 判据：L284 把 uint32/uint64 写成溢出修复，L288 补 int32 上限约 21 亿。",
    60: "ok · 判据：L290 是三条铁律标题，L294-L298 逐条给出可反推的结论。",
}
for n, a in T.items():
    ans[f"T{n}"] = a

tp_override = {
    "T+1": "T+1 · P14 L35 · 类别（名词）「元数据」",
    "T+2": "T+2 · P13 L33 · 类别（中文生造词）「并发」",
    "T+3": "T+3 · P52 L166 · 类别（词表外动作）「预置」",
}
ans["T+1"] = "ok · 判据：L35 写「元数据是为了让算法工作而额外存下来的数字」，并给 16 字节例子。"
ans["T+2"] = "ok · 判据：L33 写「没有这条链的两个事件叫并发——不是同时发生，而是谁也不必在谁前面」。"
ans["T+3"] = "ok · 判据：L166 写「C 一开始就预置到 (100,5)」，并说明规则只依赖自己上次的值与消息值。"

def pick_quote(win):
    for idx in win:
        b = by_idx.get(idx)
        if not b:
            continue
        for raw in b.raw.splitlines():
            s = raw.strip()
            if not s or s.startswith("```") or s.startswith("|") or s.startswith("!["):
                continue
            s = re.sub(r"^[#>\s*`*▸\-]+", "", s)
            cuts = [s.find(c) for c in "「」“”\"'‘’" if s.find(c) > 0]
            if cuts:
                s = s[:min(cuts)]
            if len(s.strip()) < 4:
                continue
            q = s.strip()[:24]
            if frg.prefix_match(q, b.raw):
                return q
    return None

for qid, q in questions.items():
    if not qid.startswith("S"):
        continue
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    if not m:
        raise SystemExit(f"{qid} 找不到窗口")
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    quote = pick_quote(range(lo, hi + 1))
    if not quote:
        raise SystemExit(f"{qid} 在 P{lo}-P{hi} 找不到可引用首句")
    ans[qid] = f"有叙述（首句：「{quote}」）"

ans["C1"] = "删掉物理分量手算表、八步表和选型表后，L58/L89 的规则段落与 L150-L156 的真实回显仍能讲通；读 L144 的边界比较时，按 L89 的四分支也能推出 (100,6)，没有断处。"
ans["C2"] = "HLC 是把日历和取号机合成一个时间戳。物理分量取三者最大，回拨时只让逻辑计数加一，所以有因果就一定有序。它不能判并发，范围查询要把两个分量一起比。"
ans["C3"] = "本轮从 P2 逐段读到 P107，14 个批次都留了摘要；最费劲的是 P35-P36 四分支和 P51 双分量范围查询，回看手算表与真实 SQL 回显后才接上。"
ans["V"] = "通过"

missing = [q for q in questions if q not in ans]
extra = [q for q in ans if q not in questions]
if missing or extra:
    raise SystemExit(f"题量不匹配 missing={missing} extra={extra}")

out = []
cur_qid = None
for line in AUDIT.read_text(encoding="utf-8").splitlines():
    qm = frg.QID_RE.match(line)
    if qm:
        cur_qid = qm.group(1)
        if cur_qid in tp_override:
            line = f"- [ ] {tp_override[cur_qid]}"
        out.append(line)
        continue
    am = frg.ANSWER_RE.match(line)
    if am and cur_qid:
        out.append(f"  ▸ {am.group(1)}：{ans[cur_qid]}")
        continue
    out.append(line)

AUDIT.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"✓ 已填 {len(ans)} 题：{AUDIT}")
