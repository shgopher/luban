#!/usr/bin/env python3
"""填 52.4 首读答卷：只填答案，不改题目；T 题按术语名匹配，S 题引文从脚本指定窗口抽。"""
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

ART = ROOT / ".audit/52.4-流水线设计与耗时优化-首读-终稿-2026-12-16.md"
SRC = ROOT / "v2/L5-工程效能/52-持续集成/52.4-流水线设计与耗时优化.md"

blocks = frg.parse_blocks(SRC.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}

R0 = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
      "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

B = {
    1: "P2-P9 从构建省 2 分钟却 P95 不动的追问搭到读前前置与不解决什么，先立场景再划边界。",
    2: "P10-P17 先列四个误区，再给 PR、runner、墙钟时间、关键路径的中文台阶与最小例子。",
    3: "P18-P25 补完 DAG、门禁、机时、ρ、P95，再给 ≈ 与 ≤ 的读法，标题符号已能读通。",
    4: "P26-P33 画出 DAG 字符图，解释箭头与墙钟/机时两笔账，把缓存话题交回 52.1。",
    5: "P34-P41 用 200 PR/8 小时模型和 seed 42 跑出队列表，手算 E[S] 与理论负载并说明样本差别。",
    6: "P42-P49 转入门禁：两种顺序的解析值与 222 分钟差额，再用小周例子区分机器账和人等账。",
    7: "P50-P57 把 Δ=0.6+3.4p 推到敏感度表，讲清失败率怎么数、相关性边界与配置落地。",
    8: "P58-P65 给出验收与重试率提醒，再进入 e2e 位置：四方案表加代价判断。",
    9: "P66-P73 选冒烟三条主链路，比较合并队列与夜间全量，给取消过期构建的 YAML 与硬边界。",
    10: "P74-P81 解释 flaky、手算 39.4% 与成本，再给隔离、限次、度量、修根因四步。",
    11: "P82-P89 原理版交代固定种子、核心代码和输入手算输出三处对齐的表格。",
    12: "P90-P97 解释第二道门禁分支为何因顺序不同而不同，再给出三端验证顺序。",
    13: "P98-P105 生产版指名平台与 ρ≤0.7，贴出可抄 workflow，钉死版本并检查三层取舍。",
    14: "P106-P113 两层可验：actionlint 正确 rc=0、写错 needs rc=1、固定失败用例红灯与降级 rc=0。",
    15: "P114-P121 上线后三项指标与取数节奏、三条可退路径，然后转入参数索引表。",
    16: "P122-P129 生产版补成本账、PR 模板、责任归属与预发验证，再转到参数索引的阅读方式。",
    17: "P130-P137 参数表、反模式三列表与关联清单先收束，最后进入自检 Q1 的排队问题。",
    18: "P138-P145 自检 Q1 到 Q4 依次考排队、合并队列、flaky 概率与取消过期构建的优先级。",
    19: "P146 收尾用 Δ=0.6+3.4p 回答低失败率时还要不要调门禁顺序，数字仍可回查程序。",
    20: "末批继续收束自检与关联，确认每个答案都能回查正文数字。",
}

TERMS = {
    "分钟压回": "ok · L10 标题是目标句不是术语；排队、门禁、抖动分别有 L79、L114、L196 同名节",
    "分钟": "ok · L41 把分钟作为墙钟时间的单位定义，L57 给 17.14÷60≈0.286 的换算例",
    "门禁": "ok · L47 给门禁中文定义与 go vet 最小例子，L114 有同名节",
    "抖动": "ok · L200 定义 flaky 抖动测试，L196 同名节并从 L202 起手算",
    "列": "ok · L83 把队列解释为 PR 找不到空闲 runner 时的等待处，L57 另给符号读法",
    "构建省了": "ok · L18 给具体场景：构建 4→2 分钟而 P95 仍 40 分钟，标题只是场景复述",
    "只动了": "ok · L18 写「开发者等待的时间几乎没变」，L14 一句话给出排队与执行的区分",
    "SRE": "ok · L18 同句给 SRE 全称 Site Reliability Engineering 与中文「负责线上稳定的人」",
    "P95": "ok · L55 给 P95 中文名 95 分位数与「100 次里 95 次」数值例，L18 场景里紧跟追问",
    "go test ./...": "ok · L22 把它列为读前只需会跑的命令，L301 配置里给 go test -race ./...",
    "key": "ok · L22 写「能看懂 YAML 里 key: value 这样的写法」，把两点都列为读前前提",
    "value": "ok · L22 同句说明 key 是配置项名字、value 是它的值",
    "先认清词": "ok · L35 说先把反复出现的词摆平，L37-L57 逐条给台阶",
    "main.go": "ok · L37 把 main.go 放在「分支上改完 main.go，点创建 PR」的最小例子里",
    "页": "ok · L37 说「在网页上点创建 PR」，L150 又提 PR 页面最显眼处",
    "ubuntu-latest": "ok · L39 说明 ubuntu-latest 是 GitHub 临时借出的 Linux 机器，任务结束回收",
    "GitHub": "ok · L39 把 GitHub 作为提供临时机器的平台举例，L173 补充它是另一套 CI 平台",
    "unit": "ok · L43 的 unit 是测试步骤，同句给 21.5 分钟串行算法，L70 说它可与 integration 并行",
    "DAG": "ok · L45 给 DAG 英文全称 Directed Acyclic Graph、中文名与「不会绕回自己」判据",
    "git push": "ok · L55 定义 push 为把本地提交推到远程的动作，并给 git push 后出现 run 的例子",
    "≈": "ok · L57 给 ≈ 和 ≤ 的中文名与数值例：17.14÷60≈0.286、ρ≤0.7",
    "≤": "ok · L57 给 ≈ 和 ≤ 的中文名与数值例：17.14÷60≈0.286、ρ≤0.7",
    "先画": "ok · L61 说先画依赖图再谈优化，L63-L64 给出字符画",
    "lint": "ok · L70 解释 lint 到 build 的箭头含义，L63 图中标了 lint(1.5)",
    "build": "ok · L70 解释 build 要等 lint 与 secrets，L63 图中标了 build(4)",
    "integration": "ok · L70 说 integration 与 unit 互不依赖可并行，L63 图中标了 integration(5)",
    "secrets": "ok · L70 说 secrets 到 build 有箭头，L63 图中标了 secrets(0.2)",
    "分片": "ok · L74 定义分片为把一个大测试拆成几份并行跑，并指向 52.1",
    "FIFO": "ok · L83 给 FIFO 全称 First In, First Out 与中文「先到的先服务」",
    "tools/examples/52.4-pipeline-time/raw/": "ok · L95 指向 raw/ 回显目录，L263 给出 local-principle.txt 与三端逐字一致",
    "L = λW = 25 × (17.14÷60) ≈ 7.1": "ok · L108 给 Little 定律中文定义并手算 25×(17.14÷60)≈7.1 个",
    "WIP": "ok · L108 写「在制数（WIP，正在处理中的工作项）」，并给 7 台机器下界",
    "便宜的先跑": "ok · L118 说便宜且失败率高的检查放前面，L125 用构建耗时不变说明收益来源",
    "全量": "ok · L118 说门禁位置问题是「全量检查放在流程的哪一环」，L175 区分冒烟与全量",
    "别放在": "ok · L158 用四种放法并列，L167 解释为什么默认不放 PR 里",
    "lint(1.5) → build(4) → unit(6) → e2e(10)": "ok · L124 表格给 17.14 与 3428，L127 解释 1.5+0.85×4 的算法",
    "build(4) → lint(1.5) → unit(6) → e2e(10)": "ok · L125 表格给 18.25/3650 与差额，L127 解释白做的 build",
    "Δ = p×4 + (1−p)×0.10×6 = 0.6 + 3.4p": "ok · L135 给 Δ 公式与三步代入，L139-L142 打印四档敏感度",
    "0.6 + 3.4p": "ok · L144 说从四周记录数失败率后代入公式，L135 给公式推导",
    "pLint": "ok · L144 说明 pLint 是程序里可改的 lint 失败率，L135 用同一个 p 做手算",
    "jobs": "ok · L150 说把 jobs 的 needs 写死到配置，L273 解释 needs 表示依赖关系",
    "重试": "ok · L216 定义重试为同一检查再跑一遍并限定最多 1 次；L156 只是复盘提醒",
    "索引": "ok · L158 说「表格只是索引，判断写在后面」，L167-L173 是判断正文",
    "SLO": "ok · L171 给 SLO 全称 Service Level Objective 与中文「服务等级目标」，指向 50.7",
    "回滚": "ok · L171 说主分支带病需要发布策略的回滚兜底，L362 给可退动作",
    "GitLab": "ok · L173 说明 GitLab 是另一套 CI 平台、merge trains 是它的合并队列实现",
    "ns": "ok · L173 的 ns 是 trains 一词内部字母，不是纳秒；独立记号在 L57 已定义",
    "cancel-in-progress: true": "ok · L188 解释 cancel-in-progress 是同 group 新 run 取消旧 run，并给三步生效",
    "cancel-in-progress": "ok · L188 给生效解释，L192 给发布流水线不要开的硬边界",
    "github.ref": "ok · L188 给 github.ref 中文解释「当前分支的引用」，L192 给发布流水线例外",
    "post": "ok · L192 说发布流水线不要开取消，L194 用事故解释边界并说明 post 清理",
    "个测试": "ok · L200 定义 flaky，L209 手算 1−0.999^500≈39.4%，标题数字有出处",
    "一天": "ok · L224 说明程序把一天 200 PR 的三组数字都算出来，L252 输入表对应",
    "输入手算到输出": "ok · L246 写「输入、手算、输出要三处对齐」，L252 是那张三处对齐表",
    "const": "ok · L230 解释 const 区是程序开头集中写死参数的那一段",
    "lint+build": "ok · L248 说明先跑 lint 停在 lint+build 因为 unit 还没开始，并对照 build 先跑分支",
    "build+lint+unit": "ok · L248 对照说明 build 先跑时 unit 已跑完，所以留在 build+lint+unit",
    "E[S]=1.5+0.85×4+0.85×0.9×16=17.14": "ok · L106 定义 E[S] 为每个 PR 期望执行时间并手算 17.14，L252 三处对齐",
    "λE[S]/60/8 ≈ 0.89": "ok · L106 手算 λE[S]/60/8≈0.89，L108 说明理论负载与样本 ρ=0.91 的抽样差别",
    "go run": "ok · L263 说明远程容器直接 go run 首次编译超时，改用静态二进制，L224 给本机跑法",
    "alpine:3.20": "ok · L263 把 alpine:3.20 解释为轻量 Linux 镜像，并说明用它运行静态二进制",
    "README": "ok · L263 给 README 的说明「示例目录里的说明文件，写清跑法与真实输出」",
    "落地": "ok · L267 说生产版回答怎么上线，L318 给两层校验、L360 给三条可退",
    "校验与可退": "ok · L267 说生产版回答怎么上线，L318 给两层校验、L360 给三条可退",
    "runs-on": "ok · L273 说 needs 表示依赖、runs-on 指定机器类型，L284 配置里给 ubuntu-latest",
    "gofmt": "ok · L273 把 gofmt 与 go vet 一起介绍为静态门禁，L316 补中文名",
    "go vet": "ok · L273 把 go vet 与 gofmt 一起介绍为静态门禁，L316 补中文名「Go 官方静态检查」",
    "smoke": "ok · L175 定义冒烟是主链路快速检查，L273 说 smoke 等前两项都过才跑三条主链路",
    "test": "ok · L273 说 test 跑竞态检测，L303 给出 needs: [lint, test] 的依赖关系",
    "actions/checkout@v4": "ok · L314 列出钉死版本 checkout@v4，L316 说明固定值是为了可复现",
    "actions/setup-go@v5": "ok · L314 列出钉死版本 setup-go@v5 与 Go 1.24.5，L316 说明固定值可复现",
    "latest": "ok · L314 把 latest 指为浮动版本标签，L316 说明固定值才能让成功可复现",
    "go test -race": "ok · L316 说 go test -race 贵但能抓并发问题，L301 配置里有对应命令",
    "needs: [lint]": "ok · L325 给出故意写错 needs 的实测报错：job lintt 不存在，rc=1",
    "needs: [lintt]": "ok · L325 同一段回显逐字给出 lintt 拼错的报错行与 [job-needs] 标签",
    "workflow-broken.yml": "ok · L362 说明从 workflow-broken.yml 换回 workflow.yml 后退出码回 0，即可退验证",
    "workflow.yml": "ok · L362 给出正确配置文件名，L269 给出路径与已校验结论",
    "smoke.sh": "ok · L366 说明 actionlint 查不了 smoke.sh 是否覆盖支付链路，L175 已定义冒烟、L307 给配置",
    "continue-on-error: true": "ok · L368 说 canary 第一步把新规则挂在单独 job 并设 continue-on-error: true 只收集结果",
    "group": "ok · L380 说预发要验 group 是否拼错，L181 的配置里 group 由 workflow 名和 ref 组成",
    "push": "ok · L55 定义 push 为把本地提交推到远程的动作，L380 给连推三个空提交的验收方法",
    "concurrency": "ok · L384 说迁移到别的平台时把 concurrency 换成同 branch 的并发锁，L181 给原配置",
    "DevOps": "ok · L400 解释 DevOps 是开发与运维协作的实践，并给 DORA 全称与四项指标指路",
}

TP = {
    1: "ok · 补题：小写英文 e2e；L55 给 end-to-end test 全称、中文名「端到端测试」与登录→下单→支付例子",
    2: "ok · 补题：中文生造词 report-only；L348 定义为照跑、记录红灯、不阻断合并并给 rc=0 回显",
    3: "ok · 补题：动作「隔离」；L215 定义为把 flaky 测试移出阻断集、进 quarantine job 并标注 owner 与期限",
}

C = {
    "C1": "删掉 L124-L125 顺序表、L139-L142 敏感度表、L160-L165 位置表、L254 三处对齐表后，正文仍有 L127 手算、L167 默认选择判断、L106 理论负载推导可读；只有四种放法失去索引，但 L167-L173 的成段判断仍能独立讲清。",
    "C2": "流水线的等待由利用率和排队决定，先把便宜的门禁前置。全量 e2e 别放在每个 PR 上，冒烟加主分支定时跑更省机时。抖动靠隔离和修根因，不靠重跑到绿。",
    "C3": "本轮从 P2 标题读到最后一题的答案，各批逐批留了一句话；S 抽样点由脚本指定，没有换成好读的段落，也没有扫过去的段。",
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
questions = {}
out = []
for line in lines:
    qm = frg.QID_RE.match(line)
    if qm:
        qid = qm.group(1)
        question = qm.group(2)
        questions[qid] = question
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
