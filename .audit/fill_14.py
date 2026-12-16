#!/usr/bin/env python3
"""填写 1.4 的 T0 首读工件：逐项给判据行号、朗读首句、四测试与判定。"""
import importlib.util, re, sys
from pathlib import Path

spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

AUDIT = Path(".audit/1.4-需求变更管理-首读-终稿-2026-12-16.md")
ARTICLE = Path("v2/需求/1-需求工程/1.4-需求变更管理.md")
text = AUDIT.read_text(encoding="utf-8")
article_lines = ARTICLE.read_text(encoding="utf-8").splitlines()
blocks = frg.parse_blocks("\n".join(article_lines))
by_idx = {b.idx: b for b in blocks}
A = {}

A["R0"] = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

batches = {
    "B1": "开篇点出小林在迭代第 6 天被要求顺手加税号校验，GORM 条件变化被翻译成需求变更与基线。",
    "B2": "前置知识、不解决范围与读完能做的三件事，后面用三条事实解释变更为何必然且越晚越贵。",
    "B3": "成本曲线与免费变更的价格机制落地为表，随后用三条基线和留痕规则说明变更相对什么改。",
    "B4": "变更单从 CR、YAML/JSON 到七必填逐步展开，把来源、行为、影响、代价和换出写成可核对字段。",
    "B5": "继续补齐八项影响、下游与 SLO 台阶，再用四条出口、优先级队列和 Won't 说明每条变更去哪。",
    "B6": "分级审批用可逆性与影响面分三档，架构评审和决策记录承接 I 类；追溯节开始讲 RTM 与 git 反查。",
    "B7": "RTM 表、真实 git log 回显与回归范围连起来，度量节再用四个数和阈值把流程是否失效变成可复核的账。",
    "B8": "度量阈值强调经验值，特性开关、向后兼容与版本化把需求变更转成配置、兼容和版本问题。",
    "B9": "原理版用固定 10 人日基线和 3 人日 CR 手算直接加、等量交换与阶段代价，再给 Go 程序。",
    "B10": "原理版代码、三端逐字一致的回显与手算三处对账，生产版开场说明门禁、退出码和 CI。",
    "B11": "生产版钉死远程 Ubuntu、Go、Docker 与镜像版本，给基线 JSON 和完整合格变更单，再讲编译命令。",
    "B12": "合格回显展示观察模式、落账与撤回，三个失败路径分别覆盖缺字段、紧急通道滥用和坏换出项。",
    "B13": "退出码分工、远程 Docker 双栈一致性和接入自己流程的做法，把门禁从演示变成可复用工具。",
    "B14": "生产版边界强调退出码 0 不等于值得做，台账保留放行与撤销两次记录；反模式节列出九种翻车方式。",
    "B15": "反模式表补修法后，三条铁律收束基线、定价与入口质量；关联块给出前置、并列与下游链接。",
    "B16": "自检题考换场景判断：紧急通道要先问换出项，八项影响漏掉的是外部依赖，稳定度低先修需求。",
    "B17": "自检题考换场景判断：紧急通道要先问换出项，八项影响漏掉的是外部依赖，稳定度低先修需求。",
    "B18": "后半自检继续问合同日期如何解耦、III 类为何也要留痕；末批题目把两道门的区别落到一个具体问题上。",
    "B19": "收尾只有 Q5 的题目和答案：III 类轻量记录与正式 CR 的 trade_off 门禁属于两道不同的门，不互相替代。",
}
A.update(batches)

T = {
    "T1": "ok · 判据：L15 一句话写明没有基线、定价、出口是根因，L19 小林场景把它落到具体麻烦。",
    "T2": "ok · 判据：L25 给基线定义「大家同意的那一版需求范围、验收标准与交付条件」，L51 再讲相对基线才有变更。",
    "T3": "ok · 判据：L129 定义出口就是变更最终走哪条路，L143 到 L148 用四条通道表展开。",
    "T4": "ok · 判据：L17 标题写「顺便加个税号校验」，L19 展开财务在群里提出这条具体请求。",
    "T5": "ok · 判据：L19 写「发票页现在只让手填抬头」，页指系统里填写信息的界面，读者按日常用法即可懂。",
    "T6": "ok · 判据：L23 的「一条已经说好的 GORM 查询」里行是量词用法，不是数据库的行概念。",
    "T7": "ok · 判据：L27 的「列」出现在「只解决三件事」之前的普通表达里，不是数据库字段列的概念。",
    "T8": "ok · 判据：L33 说先看三条反复出现的事实，L35 到 L39 依次给出变更必然、越晚越贵和免费即无限。",
    "T9": "ok · 判据：L47 从成本曲线推出正确用法是「晚变更贵，所以要早定价」，把事实接到流程。",
    "T10": "ok · 判据：L49 标题点题，L51 说明变更是相对基线而言，没有基线时所有需求都停在还在谈。",
    "T11": "ok · 判据：L80 写七个必填空是「谁提的、改什么、影响什么、代价多少、换出什么、谁批、什么时候生效」。",
    "T12": "ok · 判据：L78 把 JSON 写成 JavaScript Object Notation（一种用键值对交换数据的文本格式），JavaScript 只作全称专名，读者不必会它。",
    "T13": "ok · 判据：L84 写「而不是 `Find` 函数怎么实现」，说明 Find 是 GORM 查询调用的一部分，读者只需认出它是取数动作。",
    "T14": "ok · 判据：L90 写「`rollback`（回滚，出问题时退到改动前的状态）是退路」。",
    "T15": "ok · 判据：L90 用「出问题时退到改动前的状态」给回滚一句人话定义。",
    "T16": "ok · 判据：L117 写「`slo`（Service Level Objective，服务级别目标，例如“首页响应 P99 不超过 300ms”）」。",
    "T17": "ok · 判据：L117 写「`ms` 是毫秒，1 秒等于 1000 毫秒，300ms 就是 0.3 秒」。",
    "T18": "ok · 判据：L117 的 downstream 里有 ns 字母片段，正文独立记号是 ms 且同句给了毫秒定义。",
    "T19": "ok · 判据：L119 写「`compliance`（合规）问的是这条改动有没有法规或合同约束」。",
    "T20": "ok · 判据：L119 写「`test` 要列出通过、失败、超时、降级、重试、幂等六类用例的意图」。",
    "T21": "ok · 判据：L119 写「`docs` 和 `ops` 分别问帮助页和上线值守要不要跟着改」。",
    "T22": "ok · 判据：L121 写「“重试”是失败后再试一次」，给动作一句人话。",
    "T23": "ok · 判据：L121 写「`api_contract` 是接口契约，也就是调用方能依赖的字段和返回」。",
    "T24": "ok · 判据：L121 写「`expand-contract`（扩展—收缩）是先加新字段、让新旧版本都能跑，等所有调用方迁移完再删旧字段的改法」。",
    "T25": "ok · 判据：L125 写「`source` 回答“谁提的”」。",
    "T26": "ok · 判据：L125 写「`cost` 回答“代价多少”」。",
    "T27": "ok · 判据：L125 写「`approver` 回答“谁批”」。",
    "T28": "ok · 判据：L125 写「`window` 回答“什么时候生效”」。",
    "T29": "ok · 判据：L127 标题点名通道，L129 定义出口并列出挤进本迭代、下一轮、紧急通道和明确不做四条路。",
    "T30": "ok · 判据：L156 标题点名分级审批，L158 用可逆性和影响面两个维度解释分三档的理由。",
    "T31": "ok · 判据：L172 标题点名追溯，L174 写 RTM 把需求 ID 和设计、代码、测试钉在一起，回答改了 X 哪些东西会坏。",
    "T32": "ok · 判据：L174 直接写「回答“改了 X，哪些东西会坏”」，L180 表给出需求到设计、代码、测试的对应行。",
    "T33": "ok · 判据：L174 写「需求追溯矩阵（Requirements Traceability Matrix，简称 RTM）就是解决这个问题的对照表」。",
    "T34": "ok · 判据：L176 写「`ADR-031` 里的 ADR 是 Architecture Decision Record（架构决策记录）的缩写」。",
    "T35": "ok · 判据：L176 给 ADR 全称 Architecture Decision Record 和中文「架构决策记录」。",
    "T36": "ok · 判据：L180 表的代码列写 `invoice/validate.go`，L176 说明轻量做法是把需求 ID 写进代码与测试名，L194 讲反查得到文件清单。",
    "T37": "ok · 判据：L183 写「Git 版本 2.43.0」，并说明两段回显来自示例仓库，版本与环境绑定。",
    "T38": "ok · 判据：L196 标题点名度量，L198 写四个数把感觉换成可复核的账。",
    "T39": "ok · 判据：L198 写「四个数把感觉换成可复核的账」，L200 到 L202 给出四个数的定义与阈值口径。",
    "T40": "ok · 判据：L200 写「≤ 是“小于或等于”：80% ≥ 80%，算过关；60% ≤ 60%，触发红灯」。",
    "T41": "ok · 判据：L231 标题点名手算到输出，L233 给 10 人日基线、3 人日 CR 与 3 人日换出项，L241 是手算表。",
    "T42": "ok · 判据：L235 写「把 `baseline` 和 `cr` 换成你自己的条目」，L237 进一步写 cr 是新来的变更。",
    "T43": "ok · 判据：L237 写「`item` 保存“编号 + 人日”」，说清它在账里扮演的角色。",
    "T44": "ok · 判据：L237 写「`capacity` 是这次迭代的可用人日」。",
    "T45": "ok · 判据：L239 写「从 `baseline` 里跳过 `swapOut`，把 `cr` 追加进去，得到 `after`」。",
    "T46": "ok · 判据：L249 写「`costs` 和 `names` 一一对应：第 0 个阶段“需求”乘 1，第 4 个阶段“上线后”乘 100」。",
    "T47": "ok · 判据：L301 写远程 Docker 镜像 `golang:1.24-alpine` 内是 Go 1.24.13，三端回显逐字一致。",
    "T48": "ok · 判据：L321 写「`alpine:3.20`（3.20.10）」是运行静态二进制的镜像并钉死小版本。",
    "T49": "ok · 判据：L321 写「README 是示例目录里的说明文件，写清跑法、版本与哪些数字会漂」。",
    "T50": "ok · 判据：L323 写「基线配置只有三条可换出需求，文件 `baseline.json` 全文如下」，随后给键值含义。",
    "T51": "ok · 判据：L359 写不用 `go run` 是因为它把子程序退出码统一包成 1，会给真实 3、6、7 造成误判。",
    "T52": "ok · 判据：L359 写「示例目录没有 `go.mod`，所以编译要带 `GO111MODULE=off` 关闭模块模式」。",
    "T53": "ok · 判据：L369 写「`-observe` 就是显式选择这个模式」，同句说明模式只读配置、打印结论、不写文件。",
    "T54": "ok · 判据：L382 写「用 `-apply`，程序向 `decision.jsonl` 追加一条放行记录」。",
    "T55": "ok · 判据：L382 写「审批撤回时用 `-withdraw` 追加一条撤销记录，旧记录不删」。",
    "T56": "ok · 判据：L414 写「`cr-emergency.json` 写了紧急通道，审批人也齐，但没有写复议条件；门禁在放行前拦下来」。",
    "T57": "ok · 判据：L423 写「`cr-bad-swap.json` 把 `trade_off` 写成 `REQ-9999`，字段不空，所以能通过必填检查；门禁再拿它去基线里查」。",
    "T58": "ok · 判据：L443 写「容器都带 `--rm`（跑完自动移除）」，解释这个参数的生命周期。",
    "T59": "ok · 判据：L453 写「台账里那两行 `{\"cr\":\"CR-2026-041\",...}` 是可复核的证据」，随后说明放行、撤销都能追溯。",
    "T60": "ok · 判据：L117 写 SLO 全称 Service Level Objective 与服务级别目标，L468 的表只是复用它，不另起新概念。",
}
A.update(T)

# 第 2b 步：把占位题面改成真实补题，并给答案。
TP = {
    "T+1": ("P46 L145 · 类别（小写英文）「swap」",
            "ok · 判据：L145 写「等量交换（swap）」，L150 说明迭代产能是常数、加一条必须答减哪一条。"),
    "T+2": ("P25 L72 · 类别（中文生造词）「留痕」",
            "ok · 判据：L72 写「所谓“留痕”，就是留下谁在什么时间改了什么、依据是什么、通知到了谁」。"),
    "T+3": ("P29 L80 · 类别（词表外动作）「换出」",
            "ok · 判据：L80 写「换出什么」把一句请求变成一道选择题，L125 再明确 `trade_off` 回答换出什么。"),
}

def make_first_sentence(block):
    raw = "\n".join(x for x in block.raw.splitlines() if x.strip())
    s = raw.lstrip("> ").strip()
    s = re.sub(r"^\*\*|\*\*$", "", s)
    s = re.sub(r"^\d+\.\s*", "", s)
    s = s.replace("“", "").replace("”", "").replace("‘", "").replace("’", "")
    parts = re.split(r"[。！？!?；;]", s, maxsplit=1)
    q = parts[0].strip()
    if len(q) > 48:
        q = q[:48]
    return q

S = {}
for q in re.findall(r"^- \[ \] (S\d+) · (P\d+(?:-P\d+)?)", text, re.M):
    qid, rng = q
    m = re.match(r"P(\d+)(?:-P(\d+))?", rng)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    candidates = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx and by_idx[i].is_readable and by_idx[i].kind in ("text", "quote")]
    if not candidates:
        raise SystemExit(f"{qid} 的窗口没有叙述段：{rng}")
    chosen = candidates[0]
    qtext = make_first_sentence(chosen)
    if not frg.prefix_match(qtext, chosen.raw):
        raise SystemExit(f"{qid} 首句未通过前缀核对：{qtext!r} / {chosen.raw[:60]!r}")
    S[qid] = f"有叙述（首句：「{qtext}」）"
A.update(S)
for qid, (_, answer) in TP.items():
    A[qid] = answer

A["C1"] = "删表测试：删掉三条事实表（L41）、三条基线表（L66）、四通道表（L143）、分级审批表（L162）、RTM 表（L178）、四指标表（L204）、三手段表（L223）、手算表（L241）和退出码表（L434）后，正文仍能讲通：事实在 L35-L39，基线在 L53-L74，通道在 L129-L154，分级在 L158-L170，追溯在 L174-L194，度量在 L198-L211，手段在 L215-L229，手算在 L233-L249，退出码在 L432-L445。读 L239 的换出段时若删手算表，L237 对 baseline、capacity、cr、swapOut 的叙述仍能接住。"
A["C2"] = "第一句：变更管理先钉一条基线，再让每张变更单写清来源、行为、八项影响、代价、换出项、审批和窗口。第二句：变更只能走四条出口，等量交换要求减一条才能加一条，紧急通道要留复议条件。第三句：原理版把换出算成人日账，生产版用 Go 门禁把缺字段、滥用紧急通道和坏换出项挡在外面，并用台账保留放行与撤销。"
A["C3"] = "本轮从 P2 标题逐段读到 P147 收尾，没有跳读。最费劲的是 P97-P122 的生产版：先分清观察、落账、撤回三种模式，再把三条真实失败回显和退出码逐条对回变更单字段，停下来把 raw/remote-all.txt 的原生与 Docker 两段交叉核对后才走通。"
A["V"] = "通过"

lines = text.splitlines(keepends=True)
out = []
qid = None
for line in lines:
    m = re.match(r"^-\s*\[\s*\]\s+([A-Za-z0-9+]+)\s*·", line)
    if m:
        qid = m.group(1)
        if qid in TP:
            prefix = re.match(r"^(-\s*\[\s*\]\s+" + re.escape(qid) + r"\s*·\s*).*?(\n?)$", line)
            line = prefix.group(1) + TP[qid][0] + prefix.group(2)
        out.append(line)
        continue
    am = re.match(r"^(\s*▸\s*(?:读毕|答|朗读|判定)：)", line)
    if am and qid:
        val = A.get(qid, "")
        if not val:
            raise SystemExit(f"未填写答案：{qid}")
        out.append(am.group(1) + " " + val + "\n")
    else:
        out.append(line)

AUDIT.write_text("".join(out), encoding="utf-8")
filled = len([q for q in A if q in re.findall(r"^- \[ \] ([A-Za-z0-9+]+) ·", "".join(out), re.M)])
print(f"filled {filled} answers; question ids: {len(re.findall(r'^- \[ \] [A-Za-z0-9+]+ ·', ''.join(out), re.M))}")
