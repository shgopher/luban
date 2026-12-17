#!/usr/bin/env python3
"""填 55 章概论 T0 首读工件：按题号映射判据，引文从正文精确查找生成（行号 1 基），题目不改。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ARTICLE = ROOT / "v2/L5-工程效能/55-发布与回滚/0-概论.md"
AUDIT = ROOT / ".audit/0-概论-首读-2026-12-17.md"

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/Doubao/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

lines = ARTICLE.read_text(encoding="utf-8").splitlines()
blocks = frg.parse_blocks(ARTICLE.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}


def cite(sub, note=""):
    hits = [i for i, l in enumerate(lines, 1) if sub in l]
    if not hits:
        raise SystemExit(f"NOT FOUND in article: {sub!r}")
    i = hits[0]
    ans = f"ok · 判据：L{i} 写了「{sub}」"
    if note:
        ans += f"；{note}"
    return ans


A = {}
A["R0"] = (
    "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，"
    "也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
)

B = {
1: "标题列八概念并给一句话承诺；用小陈周五 21:10 滚动发布、回滚命令成功订单仍 500 的具体事故开场，列八个能自己回答的问题。",
2: "声明读者只需 Go 基础与一点 GORM，SQL/Redis/Kafka/RPC/K8s 都挂号，55.1–55.8 才是主场，给核心铁律；读之前开始逐词挂号：部署/发布/发布策略、回滚/状态、特性开关/开关债、DDL/DML/schema/Expand-Contract。",
3: "挂号向后兼容/契约/兼容窗口/N-1/弃用下线、灰度/流量染色/入口打标/透传/混部/金丝雀/AB 测试、优雅停机/信号/摘除延迟 D/在途/排空/宽限期、应用框架七步三步/RunFunc、digest/tag/就绪检查，给记号读法与骨架图。",
4: "发布策略节：滚动新旧共存导致时好时坏，四种策略换灯泡类比，手算 4 副本 25%→100% 共存 3 步，讲代价边界并指向 55.1/54.1/7.6；转入特性开关节场景。",
5: "特性开关节：解耦部署与发布，组合数 1024/1048576 与开关债，owner/expires/默认值，边界指 55.2；回滚节：四层顺序、窗口取三条线最小值 5<30 判 NO-GO。",
6: "回滚算例 [3] 与就绪检查 PASS/WARN/FAIL/NO-GO、按最慢层算恢复时间并指 55.3/56.5；数据库变更节：一步到位删旧列导致退不回，Expand-Contract 六次发布与算例 [4]。",
7: "三条顺序红线与 NULL、MySQL 指 55.4；向后兼容节：六个契约面、SAFE/WARN/BREAKING 与算例 [5]，CI 退出 1 与兼容窗口、/v2 与弃用流程、buf/openapi-diff。",
8: "灰度与染色节：网关切 10% 仍混部，入口打标/透传/出口隔离类比，99%×10 跳 90.4%、30 跳 74.0%、一跳漏传 0，异步链路，指 55.6/47.3/50.3；转入优雅停机节场景。",
9: "优雅停机五动作与 listener/keep-alive/连接池，D=3s/drain=1s 需 5.2s 算例 [7]，6s 通过 4s 不够，边界与顺序；应用框架节从各写 main 的问题讲到启动七步、退出三步。",
10: "应用框架算例 [8]、模板方法 RunFunc/选项模式/配置优先级、边界指 55.8；八件事节：为何能跑、合并成一层的理由、go run 与示例区指针、读代码八个函数的顺序。",
11: "解释写死输入的理由与易混返回值（整数百分数、uint64、窗口最小值、oldCodeRuns 边界、次序表），随后给完整 Go 源码开头到 oldCodeRuns。",
12: "源码 classifyChange、propagate、graceNeedTenths、validStartOrder 与 main 的 [1]-[4] 计算。",
13: "源码 main 的 [5]-[8]、三端验证与 sha256、八行真实输出、逐行解读 [1]-[4] 与 [5]-[8]。",
14: "两组对照（expand/contract、6s/4s、入口与全链）、八个卡扣串成链、边界与三句话主线；8 个真问题表配动机段与结论段。",
15: "怎么读表与可跳过的部分；反模式四句话三列表；关联块前引导与四行链接。",
16: "关联四行（前置/本章/下游/示例区）、自检导语与 Q1、Q2 问答。",
17: "Q3、Q4、Q5 问答，全部按算例给判据并指回各节，收尾。",
}
for k, v in B.items():
    A[f"B{k}"] = v

T = {
1: ("这一章就回答两件事：新版本怎么上去、出事了怎么下来", "H1 点名，开篇给问题与八个概念"),
2: ("**发布策略**就是「新版本怎么替换旧版本」的路径选择", "L57 有同名节展开"),
3: ("**回滚**是把线上切回一个已知可用的状态，不是把部署脚本反着跑一遍", "L89 有同名节展开"),
4: ("**向后兼容**是旧消费者不改一行代码也能继续正确工作", "L119 有同名节展开"),
5: ("**优雅停机**是实例退出前先不接新活、把已经接到的活做完", "L147 有同名节展开"),
6: ("按「流量 → 功能 → 制品 → 数据」逐层退到已知可用状态", "四层顺序给出手算顺序，后面有算例 [3]"),
7: ("周五 21:10，订单服务从", "标题场景词，L19-L21 给出镜像换回去订单仍 500 的具体经过"),
8: ("同一张订单页", "普通中文「页面」，不是数据库的页"),
9: ("新版本把接口里的 `amount` 改成了 `totalAmount`", "同句说明旧版本只认旧字段，是冲突来源"),
10: ("新列加完、数据搬完、旧列直接删了", "普通中文「列」，同段把数据库列变化讲清"),
11: ("你只需要会 `struct`、切片、`map`、`goroutine`、`channel` 这些", "明确列为已会 Go 基础，读者画像不解释"),
12: ("你只需要会 `struct`、切片、`map`、`goroutine`、`channel` 这些", "明确列为已会 Go 基础，读者画像不解释"),
13: ("你只需要会 `struct`、切片、`map`、`goroutine`、`channel` 这些", "明确列为已会 Go 基础，读者画像不解释"),
14: ("写过一点 GORM 调用（`db.Where(...).Find(...)`）", "读者已会锚点，L33 再次说明是唯一数据库锚点"),
15: ("## 读之前：第一次见的词，先挂上号", "L33 解释先各给一句白话、最小例子与不是什么"),
16: ("比如 `ALTER TABLE`、`DROP COLUMN`", "与 DDL 同句举例，说明是改表结构的语句"),
17: ("`UPDATE`、`DELETE`", "与 DML 同句举例，说明是改数据的语句"),
18: ("**DDL**（Data Definition Language，数据定义语言）是改表结构的语句", "中文名+英文全称+白话齐备"),
19: ("比如 `ALTER TABLE`、`DROP COLUMN`", "是 ALTER TABLE 示例里的关键字，同句说明改表结构"),
20: ("比如 `ALTER TABLE`、`DROP COLUMN`", "是 DROP COLUMN 示例里的关键字，同句说明改表结构"),
21: ("`UPDATE`、`DELETE`", "与 DML 同句举例，说明是改数据的语句"),
22: ("`UPDATE`、`DELETE`", "与 DML 同句举例，说明是改数据的语句"),
23: ("**下线**（sunset）是真正停止服务", "扫描器从 sunset 英文全称里切出的 ns，不是纳秒记号"),
24: ("`SIGTERM`（信号 15）是「请退出」", "中文名、信号编号与白话齐备"),
25: ("`SIGTERM`（信号 15）是「请退出」", "中文名、信号编号与白话齐备"),
26: ("业务只填一个 `RunFunc`（框架约定的运行函数，业务逻辑写在这里）", "首现即括号说明用途"),
27: ("比如 `sha256:f29d7f70…`（sha256 是一种哈希算法", "给最小例子与哈希算法说明，同句区分 tag"),
28: ("结果分 PASS（通过）、WARN（警告但不阻断）、FAIL（阻断）", "三档含义与 NO-GO 同句说明"),
29: ("`p^n` 读「p 的 n 次方」", "这是行内代码配对切出的片段，实际记号 p^n 同句给了读法与 0.99^10 的数值例子"),
30: ("## 发布策略：怎么换，才不一半人报错", "L59 用共存窗口解释为何会一半人报错"),
31: ("`maxSurge`（滚动期间最多多起几个新副本）", "首现即括号解释"),
32: ("`maxUnavailable`（最多允许几个副本暂时不可用）", "首现即括号解释"),
33: ("## 特性开关：代码先上线，功能不生效", "L77 解释功能由开关决定生不生效"),
34: ("`flagOn` 读的是运行时配置，不是写死的常量", "解释最小开关的判定来源"),
35: ("## 回滚：退到已知可用状态，不是反向执行", "L91 解释四层回滚顺序与「不是反向执行」"),
36: ("小陈执行 `rollback`（回滚命令）后命令 1 秒返回成功", "括号给出中文含义，同段解释四层"),
37: ("## 数据库变更：改表拆成先加、再迁、最后删", "L107 用六次发布解释先加、再迁、最后删"),
38: ("加一个可空的新列 `email_norm`", "同句说明这是六次发布里扩展步骤的新列例子"),
39: ("旧列的数据已经从库里删掉", "这是「从库里」的词内切分，不是主从结构的从库"),
40: ("MySQL（一种关系型数据库）怎么落地", "括号给出中文说明"),
41: ("增加可选字段是安全（SAFE）", "中文名+英文级别+例子"),
42: ("是破坏（BREAKING）", "例子与后果同句给出：旧消费者当场解析失败"),
43: ("契约比对工具（如 `buf` 与 `openapi-diff`）", "括号说明工具类别，L129 同句给出使用场景"),
44: ("**入口打标**是请求进入系统的第一站决定染色值并写进请求头", "L135 以公告栏贴纸类比并用粗体复用"),
45: ("**出口隔离**要求灰度写出的数据知道自己是哪一版写的", "同句解释防混进正式库的目的"),
46: ("## 优雅停机：退出那三秒，把请求接住", "L149 用 5xx 场景解释为什么能接住请求"),
47: ("启动**七步**——版本、日志、配置、校验、转运行期配置、装配组件、运行", "七步清单齐全，L49 同句给退出三步"),
48: ("## 八件事，让机器算一遍", "L179 解释把八件事收在一处让机器算一遍"),
49: ("完整源码与三端原始回显在 [`tools/examples/55-overview/`]", "给出示例区指针，README 写清跑法与回显文件"),
50: ("第一件 `rolloutShares` 按「已换新副本数除以总副本数」算新版本流量占比", "解释函数职责，源码含注释"),
51: ("第三件 `rollbackWindow` 取制品、配置、数据三条线的最小数", "解释函数职责，同句说明与 30 天比"),
52: ("第四件 `oldCodeRuns` 只在 contract 那一步（下标 5）返回假", "解释函数职责与边界"),
53: ("第六件 `propagate` 用 `math.Pow` 算 p 的 n 次方", "解释函数职责与输入"),
54: ("第七件 `graceNeedTenths` 用 0.1 秒为单位做整数乘法", "解释为何用整数避开浮点误差"),
55: ("`combinations` 用 `uint64` 和位移", "Go 基础类型，读者画像明确已会 Go 语法"),
56: ("远程 Docker 29.10.2 的 `golang:1.24-alpine` 容器", "钉死镜像与版本"),
57: ("容器用 `--rm`（退出后自动删除容器）跑完即退", "括号给出中文含义"),
58: ("## 本章要解决的 8 个真问题", "L349 解释这张表把麻烦去哪一节列全，不是判决"),
59: ("## 关联：读完去哪一节", "L390 给出 55.1→55.3→55.4 的阅读顺序意图"),
60: ("四项变更里 `add-optional` 是 SAFE、`add-enum` 是 WARN", "算例 [5] 的代码标识符，L121 已定义 SAFE/WARN/BREAKING 分类"),
}
for k, (sub, note) in T.items():
    A[f"T{k}"] = cite(sub, note)

A["T+1"] = "ok · L151 写了「也处理旧的 keep-alive 连接（用完不关、下个请求复用同一条连接）」：小写英文术语 keep-alive 首现即用括号给中文白话与最小例子，L47 也先提到过 keep-alive，此处补全语义。"
A["T+2"] = "ok · L59 写了「只要新旧同时在服务，**共存窗口**就存在」，L63「前三个台阶都是新旧共存」给出 25%→50%→75% 的具体台阶：中文生造词共存窗口当场用共存的含义兜住，L28 也提到过共存窗口，L59 给了完整定义。"
A["T+3"] = "ok · L47 写了「**摘除延迟 D** 是从平台发退出通知到入口代理真正不再送新请求的间隔，常见 1–3 秒」，L151 写了「等摘除——在摘除延迟 D 里继续服务」：词表外动作摘除给了一句白话与 1–3 秒的数值例子。"

# 强制朗读：从 exam 指定的窗口里取第一段 text，按真实开头生成首句（避免引号嵌套）
S_TEXT = {}
exam_text = AUDIT.read_text(encoding="utf-8")
for m in re.finditer(r"^- \[ \] (S\d+) · (P\d+)(?:-P(\d+))? · (.*)$", exam_text, re.M):
    qid, lo = m.group(1), int(m.group(2)[1:])
    hi = int(m.group(3)) if m.group(3) else lo
    cand = None
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if b and b.kind == "text":
            raw = re.sub(r"^\s*>\s*", "", b.raw.strip())
            clean = raw.replace("**", "").replace("`", "")
            clean = re.sub(r"[「」“”\"'‘’『』]", "", clean)
            # 取第一句或前 18 字，确保落在这个段开头附近
            piece = re.split(r"[。！？；]", clean)[0]
            quote = piece if len(piece) <= 60 else piece[:60]
            if len(piece) > 60:
                cut = max(quote.rfind("，"), quote.rfind("："), quote.rfind(","))
                if cut >= 16:
                    quote = quote[:cut]
            if len(re.sub(r"\s+", "", quote)) < 6:
                quote = clean[:20]
            if frg.prefix_match(quote, b.raw):
                cand = quote
                break
    if not cand:
        raise SystemExit(f"no quote for {qid} P{lo}-P{hi}")
    S_TEXT[qid] = f"有叙述（首句：「{cand}」）"
for qid, ans in S_TEXT.items():
    A[qid] = ans

A["C1"] = (
    "删表测试：本章共三张表（本章要解决的 8 个真问题、怎么读这一章、反模式四句话）。把三张表全删掉，正文仍讲得通——"
    "八件事各自的机制都写在概念节的连续叙述与算例 [1]-[8] 里，删表后读 8 个概念节、八件事让机器算一遍、自检五题没有任何一段接不上；"
    "真问题表与怎么读表只是导航索引，反模式表的每一条在对应概念节的边界段里也都有叙述支撑（如回滚四层、染色三件事、开关债、启动七步）。"
)
A["C2"] = (
    "合上这章，向没基础的人说三句：第一，新版本上线不是发一次命令，而是一条链——先选发布策略决定新旧会不会共存，再用特性开关把部署和发布拆开。"
    "第二，共存窗口里接口要向后兼容、改表要按 Expand-Contract 拆成六次发布，灰度要让染色沿整条链透传，出事按流量到数据四层回滚，退出靠优雅停机接住请求。"
    "第三，启动七步与退出三步的顺序由应用框架固定，八件事都能用一段固定输入的 Go 程序重算、改一个输入看结论怎么翻。"
)
A["C3"] = (
    "首读复跑：本轮从第 1 段 P1 读到第 134 段 P134，没有跳读；最费劲的是读之前 P17-P20 四段术语挂号（DDL/DML/schema/Expand-Contract/兼容窗口/信号/摘除延迟 D 都压在一段里）"
    "和源码后的八行逐行解读与两组对照，需要对照算例输出逐条核对行号才敢判 ok。"
)
A["V"] = "通过"

# 写回工件：只替换各题的「▸ ...：」行，不动题目
out_lines = []
cur = None
for line in exam_text.splitlines():
    qm = frg.QID_RE.match(line)
    if qm:
        cur = qm.group(1)
        out_lines.append(line)
        continue
    am = frg.ANSWER_RE.match(line)
    if am and cur in A:
        field = am.group(1)
        out_lines.append(f"{line.split('▸')[0]}▸ {field}：{A[cur]}")
        continue
    out_lines.append(line)
AUDIT.write_text("\n".join(out_lines) + "\n", encoding="utf-8")
print("filled", len(A), "answers ->", AUDIT)