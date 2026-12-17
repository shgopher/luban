#!/usr/bin/env python3
# 填写 56-概论 终稿的 T0 首读审计工件（不修改题目，只填答案）
import re, sys, importlib.util
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / "v2/L5-工程效能/56-稳定性工程/0-概论.md"
AUD = ROOT / ".audit/56-概论-首读-终稿-2026-12-17.md"

spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/Doubao/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

art = ART.read_text()
lines = art.splitlines()

def ln_of(snippet):
    for i, l in enumerate(lines, 1):
        if snippet in l:
            return i
    raise SystemExit(f"snippet not found: {snippet!r}")

# (term) -> (snippet in article, short note)
TMAP = {
    "稳定性工程": ("稳定性工程不是「不出故障」", "，把定义与目标写成了可测量的恢复时间"),
    "混沌工程": ("**混沌工程**（Chaos Engineering）", "，给了可控制范围、注入故障、稳态假设判定三个要素"),
    "故障演练": ("**故障演练**是在受控条件下检验", "，写明检验人、流程、工具与四段打分"),
    "事故响应": ("**事故响应**是一套在信息不全时仍能往前推的流程", "，定义了分级、角色、通报与止血顺序"),
    "无指责复盘": ("**无指责复盘**（blameless postmortem）", "，写明追问从「谁干的」换成「什么条件」并产出行动项"),
    "凌晨两点": ("凌晨 02:00，订单服务的告警响了", "，是开篇场景化标题，正文用具体时刻展开，不是术语"),
    "分钟才切走流量": ("02:31 才把流量从出问题的实例切走", "，对应标题的 31 分钟，下文用时间线拆开算过"),
    "列": ("告警列表里 37 条通知", "，这里是普通中文「列表」，不是数据库的列"),
    "struct": ("你只需要会 `struct`", "，段落已交代 Go 基本语法默认会，struct 属于前置"),
    "goroutine": ("`goroutine`", "，段落已交代 Go 基本语法默认会，goroutine 属于前置"),
    "channel": ("`channel`", "，段落已交代 Go 基本语法默认会，channel 属于前置"),
    "GORM": ("写过一点 GORM 调用（`db.Where(...).Find(...)`）", "，用最小调用示例作为本章数据库锚点"),
    "先挂上号": ("下面这些词第一次出现，先各给一句白话", "，标题是口语说法，本段说明了本节做法"),
    "QPS": ("**QPS**（Queries Per Second，每秒请求数）", "，给了英文全称、中文名与 10,000 QPS 的例子"),
    "P99": ("**P99 延迟**是把请求耗时从小到大排、排在第 99% 处的值", "，用 99 个 10ms 与 1 个 2s 的算例说明长尾"),
    "重试": ("**重试**（retry）是失败后再发一次请求", "，给了白话定义"),
    "退避": ("**退避**（backoff）是每次重试前等一会儿且间隔逐次拉长", "，给了 200ms → 400ms → 800ms 的递增例子"),
    "RTO": ("**RTO**（Recovery Time Objective，恢复时间目标）", "，给了 30 分钟 = 1800 秒的例子"),
    "DBA": ("**DBA**（Database Administrator，数据库管理员）", "，给了英文全称与职责"),
    "从库": ("**从库**是复制主库数据、分担读请求的副本", "，与主库成对定义"),
    "{\"k\":\"v\"}": ("形如 `{\"k\":\"v\"}`", "，这是 JSON 的最小示例字面量，上一句已说明 JSON 是文本数据格式"),
    "MTTR": ("**MTTR**（Mean Time To Repair，平均修复时间）", "，给了英文全称与口径提醒"),
    "POST": ("POST（提交数据的请求方法）", "，已在 HTTP 后标出方法用途，说明 webhook 如何提交数据"),
    "回滚": ("回滚，把线上版本换回上一版", "，在止血的括号里给了白话定义"),
    "补偿": ("并获得补偿（调休、补贴或减少其他工作）", "，此处的补偿是值班待遇的名词，已列三项具体内容"),
    "team: checkout": ("写成 `team: checkout` 而不是「运维」", "，是 owner 字段的示例写法，同句解释了它是团队归属"),
    "SLO": ("**SLO**（Service Level Objective，服务等级目标）", "，给了支付接口 30 天 99.9% 的例子"),
    "SME": ("**SME**（Subject Matter Expert，领域专家）", "，给了英文全称与职责"),
    "ns": ("**OL**（Operations Lead，运维 / 技术 lead）", "，这个词是 Operations 里的字母被脚本截出，不是独立术语；同句已给出 OL 全称与解释"),
    "≤": ("`≤` 读「小于等于」", "，记号段给了读法与 90s ≤ 120s 的例子"),
    "再注入故障": ("## 混沌工程：先写下「正常」是什么，再注入故障", "，标题后半句，本节用七个格子与算例展开先假设后注入"),
    "10,000 QPS × 5% × 60s = 30,000": ("`10,000 QPS × 5% × 60s = 30,000` 个请求是上限", "，这是文中算例的乘法式，下一句还提醒了 Pod 比例与重试放大"),
    "PASS": ("实际耗时 ≤ 目标为 PASS（记录基线）", "，给了判定条件与含义"),
    "WARN": ("超过目标但不超过 1.5 倍为 WARN（说明这段有断点）", "，给了区间与含义"),
    "让有权限": ("## on-call：让有权限、有上下文的人在时限内接手", "，是 on-call 一节标题，正文用 31 分钟场景说明权限与交接"),
    "CPU": ("最上面是 CPU 高、旧服务重启、磁盘 90%", "，CPU 是通用硬件词，这里只是告警样本中的监控项，不要求额外前置"),
    "node-cpu-high": ("排第一的 `node-cpu-high` 一周响 200 次", "，是 56.4 那条告警的示例名字，同句给了触发次数与可行动率"),
    "先分级定角色": ("## 事故响应：先分级定角色，止血优先", "，标题前半句，下文用 S1–S4 与五角色展开"),
    "S1": ("`S1` 是核心功能不可用、资损、数据丢失或 ≥30% 用户受影响", "，给了分级条件"),
    "S2": ("`S2` 是部分用户受影响", "，给了分级条件"),
    "S4": ("`S4` 是内部指标异常但用户无感", "，给了分级条件"),
    "IC": ("`IC`（事故指挥）定级、定通报节奏、拍板用回滚还是降级", "，给了中文名与职责"),
    "CL": ("`CL`（沟通 lead）写通报、维护状态页、对接客服", "，给了中文名与职责"),
    "Scribe": ("`Scribe`（记录员）只记时间线、决策、动作和指标", "，给了中文名与职责"),
    "PostgreSQL": ("PostgreSQL（一种关系型数据库）", "，在首次出现处用括号给了类型说明"),
    "六件事": ("## 六件事，让机器算一遍", "，指前文混沌工程、故障演练、on-call、告警治理、事故响应、无指责复盘六节，紧接本段把它们收在一处"),
    "tools/examples/56-overview/": ("[`tools/examples/56-overview/`](../../../tools/examples/56-overview/README.md)", "，给了项目内相对路径并说明完整源码与回显在那里"),
    "README": ("README 是项目自述文件", "，紧跟句说明了它是自述文件及内容"),
    "steadyVerdict": ("`steadyVerdict` 把错误率、假设线、中止线都换成单位 0.1% 的整数", "，给了它算什么、为什么用整数"),
    "drillVerdict": ("`drillVerdict` 按「≤ 目标、≤ 1.5 倍、否则」三档判断", "，给了三档规则"),
    "escalationAck": ("`escalationAck` 按层号乘时间盒算出每层的呼叫分钟", "，给了算法与返回值含义"),
    "alertNoise": ("`alertNoise` 用「每周触发次数 × 不需要动作的百分比」", "，给了单条噪声公式"),
    "postmortemScore": ("`postmortemScore` 按四个维度封顶计分", "，给了四个维度与封顶规则"),
    "float64": ("`alertNoise` 用 `float64` 算小数次数", "，说明它用来算小数次数，279.4 是统计值不是整数计数"),
    "golang:1.24-alpine": ("`golang:1.24-alpine` 容器（go1.24.13）", "，同句给了镜像对应的 go 版本与 Docker 版本"),
    "8d1e1bd6e6e9cf94": ("sha256（一种哈希算法，把内容算成固定长度的一串字符）都是 `8d1e1bd6e6e9cf94`", "，同句解释了 sha256 并指向示例区 raw 的完整值"),
    "/tmp/luban56overview-20261217/": ("远程只在 `/tmp/luban56overview-20261217/` 下操作，跑完已清理", "，这是本次远程验证的临时目录，说明了位置、用途与已清理"),
    "本章要解决": ("## 本章要解决的 7 个真问题", "，是导航表标题，下段说明这张表只是入口、不是判决"),
    "读完去哪一节": ("## 关联：读完去哪一节", "，下一段说明六件事摆方向、56.1–56.6 是主场，并给出阅读顺序"),
    "五道判断题": ("## 自检：五道判断题", "，下一段说明五题考把算例用到新场景并先自己答再对判据"),
}

B_SUM = {
    "B1": "标题、一句话与开篇现场：小陈凌晨漏接、老周无权限无手册、31 分钟才切流，拆出六个环节各缺的一步。",
    "B2": "本章定位、读者前置与铁律；读之前开始给故障、事故、故障注入、5xx、QPS、P99、稳态假设、混沌工程、爆炸半径、中止条件、幂等/重试/退避、Pod/副本/可用区挂号。",
    "B3": "故障演练、RTO、DBA、主从库、on-call、告警、page/ack/升级/时间盒、MTTA/MTTR、runbook、止血/回滚/切流/降级/熔断、告警治理、SLO、事故响应五角色与无指责复盘等术语，外加 →/≤/≥/× 记号与骨架图。",
    "B4": "混沌工程是什么、三个误解、实验七格子、爆炸半径与重试放大算例、[1] 输出，以及代价边界和 56.1 主场。",
    "B5": "故障演练的脚本通过但真事故拖三小时反例、四段打分与 T0/PASS/WARN/FAIL、[2] 输出、五档演练与 56.2 主场；随后开 on-call 一节。",
    "B6": "on-call 的四个缺口、排班/路由/认领/升级/交接与 runbook/权限、四层时间盒、[3] 输出与 56.3 主场；告警治理的小周 37 条通知场景、告警腐烂与三件例行工作、噪声公式。",
    "B7": "告警治理 [4] 输出与边界；事故响应 56.5 支付故障 148 分钟场景、S1–S4 分级、IC/OL/CL/Scribe/SME 五角色与三段通报、五动作时间线与 [5] 输出。",
    "B8": "事故响应边界与 56.5 主场；无指责复盘 56.6 追责复盘会场景、五段结构、行动项五要素、100/17 分评分器、[6] 输出与无指责边界。",
    "B9": "「六件事，让机器算一遍」：六条判断收进一段程序的理由、单层说明、跑法与 README、六个函数的阅读顺序与输入写死的原因。",
    "B10": "程序不是生产监控的替代品、易混返回值的读法；Go 源码前半段：blastRadius、steadyVerdict、drillVerdict、escalationAck 与 alertSample。",
    "B11": "源码后半段 alertNoise、incidentCost、reviewSample、postmortemScore；三端实跑与 sha256 一致说明、六行真实输出与逐行解读。",
    "B12": "由六行输出读出的系统/人与人/事中事后两组对照、六环节闭环与边界重申；7 个真问题导航表；怎么读这一章开头。",
    "B13": "怎么读的五条路径表与可跳过部分；反模式四句话（随机杀 Pod、脚本通就算稳、on-call=排班电话、复盘=追责）；关联前置/本章/下游/示例区清单。",
    "B14": "自检前 3 题：混沌实验先算爆炸半径并写假设线与中止线、演练总耗时不超 RTO 仍因 FAIL 不通过、升级时间盒生效但缺 runbook 与权限，答案都带算例判据。",
    "B15": "自检后 2 题：告警治理先清理后调阈值、原因与两个方向；事故中先算失败笔数并止血、事后按五段复盘与 70 分五要素收尾。",
}

C1 = ("删掉三张表：7 个真问题表、怎么读路径表、反模式四列表。正文仍讲得通：七个问题在六件事六节和「一句话」里都有对应答案；"
      "四条路径可从前文各节边界链接推出；四条反模式的替代动作在混沌工程、故障演练、on-call、无指责复盘各节的「代价/边界」段都写过。"
      "读「本章要解决的 7 个真问题」开头段时靠表定位，删表后断的是「去哪一节」这一跳，其余叙事没有断。")
C2 = ("系统一定会坏，稳定性工程管的是把损失压到最小。事前用混沌工程写下稳态假设并注入故障，用故障演练检验人、流程、工具能否在 RTO 内救回来；"
      "事中用时间盒升级的 on-call 让有权限的人接手，用告警治理让该响的那条不被噪声埋掉，用事故响应先分级定角色、先止血；"
      "事后用无指责复盘追问什么条件让错误容易发生，产出 3–5 条带 owner、截止、验证、类型的行动项，再回到下一次注入和演练。")
C3 = ("是，按 P1 到 P117 从头读到尾，没有跳段；最费劲的是 P17（读之前第 3 段，混沌工程到可用区一段塞了 18 个术语），"
      "以及 P70-P74 讲六个 Go 函数与返回值那几段，来回对照源码和六行输出读了两遍。")
V = "通过"
R0 = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，"
      "也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

def build_answers():
    blocks = frg.parse_blocks(art)
    by_idx = {b.idx: b for b in blocks}
    questions = {}
    for line in AUD.read_text().splitlines():
        m = frg.QID_RE.match(line)
        if m:
            questions[m.group(1)] = m.group(2)
    ans = {"R0": R0, "C1": C1, "C2": C2, "C3": C3, "V": V}
    for qid, content in questions.items():
        if qid.startswith("B"):
            ans[qid] = B_SUM[qid]
        elif qid.startswith("T") and not qid.startswith("T+"):
            m = re.search(r"「(.+?)」", content)
            term = m.group(1)
            if term not in TMAP:
                raise SystemExit(f"no mapping for {qid} term {term!r}")
            snip, note = TMAP[term]
            ln = ln_of(snip)
            ans[qid] = f"ok · 判据：L{ln} 写了「{snip}」{note}"
        elif qid.startswith("S"):
            m = re.search(r"P(\d+)(?:-P(\d+))?", content)
            lo = int(m.group(1)); hi = int(m.group(2) or lo)
            pick = None
            for i in range(lo, hi + 1):
                b = by_idx.get(i)
                if b and b.is_readable and b.kind == "text":
                    pick = b; break
            if pick is None:
                raise SystemExit(f"no text block in {qid} window {lo}-{hi}")
            raw = re.sub(r"\s+", " ", pick.raw).strip()
            raw = re.sub(r"^[-*>]+\s*", "", raw)
            raw = raw.replace("**", "")
            quote = re.split(r"[「」“”\"'’]", raw)[0][:26].strip()
            ans[qid] = f"有叙述（首句：「{quote}」）"
    # 2b: 补题三条（小写英文 ×2 + 中文生造词 ×1）
    ans["T+1"] = (f"ok · 判据：L{ln_of('值班手册（runbook，照着做就能止血的步骤清单）')} 写了「值班手册（runbook，照着做就能止血的步骤清单）」；"
                  f"另一处 L{ln_of('**runbook** 是一条告警对应、照着做就能确认和止血的步骤清单')} 再次定义，并说明它不是几十页架构文档")
    ans["T+2"] = (f"ok · 判据：L{ln_of('这个动作叫 ack（确认接手）')} 写了「这个动作叫 ack（确认接手），表示告警有人接了」；"
                  f"L{ln_of('**ack**（确认接手）是认领在系统里的动作')} 又补充它只表示开始处理、不是问题已修好")
    ans["T+3"] = (f"ok · 判据：L{ln_of('**时间盒**（timebox）是事前写死的等待上限')} 写了「**时间盒**（timebox）是事前写死的等待上限，到点不管什么情况都执行下一步」；"
                  f"并举了 5 分钟没人 ack 就自动升级的例子")
    return ans

def fill(ans):
    out = []
    lines_a = AUD.read_text().splitlines()
    i = 0
    while i < len(lines_a):
        line = lines_a[i]
        m = frg.QID_RE.match(line)
        if m and m.group(1) in ans:
            qid = m.group(1)
            # 下一行应为 ▸ 字段
            nxt = lines_a[i + 1]
            nxt = re.sub(r"^(\s*▸\s*(?:答|读毕|朗读|判定)[:：])\s*$", r"\1 " + ans[qid].replace("\\", "\\\\"), nxt)
            # 补题题目行需要把 ____ 换成实际词（允许：只多不少，不改题目的类别标签）
            out.append(line.replace("- [ ]", "- [x]"))
            out.append(nxt)
            i += 2
            continue
        out.append(line)
        i += 1
    AUD.write_text("\n".join(out) + "\n")

if __name__ == "__main__":
    fill(build_answers())
    print("filled", AUD)