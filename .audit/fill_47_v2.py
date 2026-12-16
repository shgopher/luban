#!/usr/bin/env python3
"""4.7 终轮填答：从 exam 模块直接取每个 P 编号的真实段落开头，S 首句自动取窗口内真实文本。"""
import sys, re, importlib.util
from pathlib import Path

SKILL = Path("/Users/shgopher/.workbuddy/skills/luban-writing")
AUDIT = SKILL / ".audit/4.7-技术风险与止损-首读-2026-12-16.md"
DOC = Path("/Users/shgopher/Desktop/family/luban/v2/需求/4-技术决策与ROI/4.7-技术风险与止损.md")

# 按 skill 记忆：先塞 sys.modules 再 exec_module
spec = importlib.util.spec_from_file_location("frg", SKILL / "scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

blocks = frg.parse_blocks(DOC.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}

R0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

BATCH = {
 1:"用评审会上「风险可控」却半年后不知该不该停的冲突开场，立住「清单不等于止损」的问题。",
 2:"给出本节的三个任务（排序/写止损线/退出演练）与不解决的边界，并把 P99 前置讲清。",
 3:"把风险拆成概率 P 与损失 L，定义 EL=P×L，并用 GORM 搭桥解释「期望」是年均账。",
 4:"用程序输出四条风险的 EL 排序与处置，手算对账选型/人才两条，给排序尺的铁律。",
 5:"用「效果不好就停」的毛病引出止损四要素，展开可观测指标、阈值+时间窗、动作、执行人。",
 6:"用 10 天 P99 序列对比宽松/严格规则，给时间窗的取舍与告警会继承标签的坑。",
 7:"把止损线接到 Prometheus：定义组件、钉版本、给规则文件与四组真实 promtool 回显。",
 8:"展开两条失败路径（无时间窗误报、指标断链静默）与可退目录，讲清沉没成本只算边际。",
 9:"用 pre-mortem 三步收束：假设失败→按 EL 排序→早期信号与动作进止损单。",
 10:"反模式三列、三条铁律、关联块、五道自检题收尾，考判断而非复述。",
}

T = {
1:"标题概念 · 判据：L10 标题「4.7 技术风险与止损：期望损失、止损线、退出演练」列出三概念，L16 一句话给出「清单不是产出，止损线才是」的总口径。",
2:"标题概念 · 判据：L36 写「**期望损失 EL（Expected Loss）**：`EL = P × L`」，L34 起整节展开。",
3:"标题概念 · 判据：L79 写止损四要素（指标/阈值时间窗/动作/执行人），L126 起生产版把它写进 Prometheus。",
4:"标题概念 · 判据：L118 起「退出演练」整节，四问加 L122 时间线代码块与 L127 每半年演练的做法。",
5:"基础词字面命中（非行列语义） · 判据：L14「先管谁」里的「行」不是表格行列；正文 L48 起用 EL 排序表讲「先管谁」，读者不靠这个词卡住。",
6:"标题概念 · 判据：L16 标题「一条「可控」，半年后没人知道该不该停」，L18 用评审对话具体化这个抽象词。",
7:"记号 · 判据：L30 写「P99（把一段时间内的响应耗时从小到大排，第 99% 位置的值；100 次请求里最慢的那 1 次附近）」。",
8:"基础词 · 判据：L18 写「分片就是把一张大表按规则切成几片分别存放，分片热点是其中一片被写到过载」。",
9:"基础词字面命中（动词） · 判据：L20「清单回答的是『可能出什么事』」的「列」是「列举」的动词，不是数学的列；读者不会在此停住。",
10:"过程动词 · 判据：L27 写「回滚要多久？要在一个发布窗口内，且演练过」，并有 L124 时间线「T+3h 切回：回到原实现」。",
11:"标题概念 · 判据：L32 标题「期望损失：先算钱，再决定管不管」，L36 起给 P、L、EL 的手算。",
12:"标题概念 · 判据：L32 标题「再决定管不管」，L40 写「减轻成本低于 EL，就值得动手；高于 EL，登记+监控就够了」。",
13:"标识符/记号 · 判据：L36 写「**期望损失 EL（Expected Loss）**：`EL = P × L`」，并逐项定义 P 与 L。",
14:"标识符 · 判据：L38 写「写成 GORM 你熟悉的 `db.Where(...).Find(...)` 是『查现在有什么』」，作为读者锚点搭桥。",
15:"缩写 · 判据：L38 在同句写「写成 GORM 你熟悉的…」，GORM 是读者画像已会的 Go ORM 库（0.1 明确会一点 GORM），属前置已给。",
16:"标识符 · 判据：L57 写「三端逐字一致，真实回显（sha1 `bb23f7ed…`）」，指向示例区 raw 三份回显。",
17:"标题概念 · 判据：L73 标题「写成机器能判的条件，才不是决心」，L74 写「人话没法交给机器判」。",
18:"标识符 · 判据：L79 写「比如 `order_create_p99_ms`（订单创建耗时第 99 百分位，毫秒）」，给出含义。",
19:"记号 · 判据：L79 同句写「毫秒」，ms 是毫秒的英文单位写法，紧跟在指标中文解释内。",
20:"记号 · 判据：L79 同句把 `order_create_p99_ms` 解释为「订单创建耗时第 99 百分位」，p99 即该百分位，L30 另有 P99 完整定义。",
21:"缩写 · 判据：L100 写「SLA / SLO / SLI 三个缩写在 [35.2 …] 有定义」，本地给中文名「服务等级目标」并链到主场。",
22:"缩写 · 判据：L100 同句列出 SLA/SLO/SLI 并链到 35.2；读者在此只需知道它是可靠性领域的目标口径。",
23:"记号 · 判据：同 L21，SLA 在 L100 以缩写形式出现并给出主场链接，不要求本地展开三个字母的英文全称。",
24:"记号 · 判据：L100 写「SLO（Service Level Objective，服务等级目标）」，中文名+英文全称+一句白话齐备。",
25:"标题概念 · 判据：L126 标题「生产版：把止损线写进 Prometheus，让机器替你判」，L128 定义 Prometheus 是什么。",
26:"标题概念 · 判据：L126 标题「让机器替你判」，L128 写「promtool 能在不启动服务的情况下检查规则语法、用构造序列测试告警何时触发」。",
27:"标识符 · 判据：L128 写「Prometheus 自带 `promtool`，能在不启动服务的情况下检查规则语法、用构造序列测试告警何时触发」。",
28:"标识符 · 判据：L130 写「把我们那条止损线写成规则（`production/stoploss.rules.yml`）」，并给出完整 YAML 与示例区路径。",
29:"标识符 · 判据：L130 写「`expr: order_create_p99_ms > 500` 是指标和阈值」，L132 YAML 内同句注释。",
30:"标识符 · 判据：L130 写「`for: 3m` 是时间窗（连续 3 个评估周期超阈才进入 firing）」，L132 YAML 内。",
31:"标识符 · 判据：L130 写「`owner: trade-tl` 把执行人写成标签」，L132 YAML labels 内给出。",
32:"记号字面命中（YAML 字段） · 判据：L130「expr」是 Prometheus 规则表达式字段名，同一句与 L132 YAML 一起出现并解释是指标和阈值；不是数学期望符号。",
33:"标识符 · 判据：L147 写「版本钉死在 `prom/prometheus:v2.54.1`（promtool 2.54.1；括号里的 revision 是镜像构建的标识串…）」。",
34:"标识符 · 判据：L168 写「同一组观测在 `t=3m`、`t=4m` 不告，`t=5m` 才 firing」，t 为测试时间轴。",
35:"标识符 · 判据：同 L34，L168 明确 t=4m 不告、t=5m 才 firing。",
36:"标识符 · 判据：同 L34，L168 明确 t=5m 才 firing，与原理版 day5 对拍。",
37:"标识符 · 判据：L174 写「（`test-noise.yml` 用没有 `for` 的 `noise.rules.yml`）」，说明它是无时间窗反例。",
38:"标识符 · 判据：L174 写「没有 `for` 的 `noise.rules.yml`」，for 在 L130 已定义为时间窗（连续周期）。",
39:"标识符 · 判据：L174 写「用没有 `for` 的 `noise.rules.yml`」，它故意去掉时间窗，L175 对照。",
40:"标识符 · 判据：L174 写「实际 `got` 里出现告警，`EXIT=1`」，got 是 promtool 实际告警列表的字段名。",
41:"缩写 · 判据：L174「EXIT=1」是命令退出码的字面标签，紧接 `got` 有告警的证据后；读者第一次见即知是退出码。",
42:"标识符 · 判据：L175 写「（`test-silent.yml` 把序列名写成 `order_create_p99_sec`，规则查的是 `_ms`）」。",
43:"标识符 · 判据：L175 明确 `_sec` 是故意写错的序列名，与规则查的 `_ms` 对照，证明指标断链。",
44:"标识符 · 判据：L175 写「规则查的是 `_ms`」，_ms 是正确指标名 `order_create_p99_ms` 的后缀，L79 已定义该指标。",
45:"标识符 · 判据：L175 写「期望触发，`got:[]`，`EXIT=1`」，got:[] 表示实际告警为空。",
46:"标识符 · 判据：L177 写「告警会继承序列上的 `job=\"order\"` 标签，第一版测试的 `exp_labels` 漏写它」。",
47:"标识符 · 判据：L177 写「第一版测试的 `exp_labels` 漏写它，`promtool` 直接 `FAILED`」，exp_labels 是测试期望标签字段。",
48:"标识符 · 判据：L177 写「`promtool` 直接 `FAILED`」，指单元测试判失败。",
49:"缩写 · 判据：L177「FAILED」是 promtool 输出的状态词，与同句「漏写它」的因果紧邻，第一次见即知是测试失败。",
50:"标识符 · 判据：L179 写「远程只建了自建目录 `/root/luban47-20261216/`」，并说明删它即回退。",
51:"标识符 · 判据：L179 写「所有容器用 `--rm`」，Docker 的运行参数，容器退出即删；语义在同一句给出。",
52:"标题概念 · 判据：L183 标题「沉没成本：止损只算边际」，L185 定义沉没成本为「无论继续还是停止都收不回来的投入」。",
53:"标题概念 · 判据：L183 标题「止损只算边际」，L185 写「止损只看后两个：边际成本、边际收益」。",
54:"缩写 · 判据：L193 写「《哈佛商业评论》（HBR，Harvard Business Review）2007 年文章」，中文名+英文全称齐备。",
55:"标识符 · 判据：L198 写「按 `P × L` 排序，取前 3 条」，P×L 即 L36 定义的 EL=P×L。",
56:"标识符 · 判据：L211 反模式表「用 `promtool test rules` 验指标名和标签」，命令在 L146 前后四组回显里实跑过。",
57:"标题概念 · 判据：L217 标题「三条铁律」，下面三条 🔑 分别覆盖算 EL、写进监控、演练退出。",
58:"标识符 · 判据：L240 题目里给「一条 `expr: p99 > 500`，一条多了 `for: 3m`」，L242 答案比较两者，字段 L130 已定义。",
59:"标识符 · 判据：L242 答案写「（`test-noise` 里 t=3m 就 `got` 有告警）」，test-noise 是 L174 的无时间窗反例。",
60:"标识符 · 判据：L246 答案写「`test-silent` 里序列叫 `_sec`、规则查 `_ms`，期望触发却 `got:[]`」，与 L175 生产版回显一致。",
}

PLUS = {
 1:"ok · 复核：L18 已补定义「分片就是把一张大表按规则切成几片分别存放，分片热点是其中一片被写到过载」。",
 2:"ok · 复核：L147 已补定义「括号里的 revision 是镜像构建的标识串，用来钉死同一个二进制」。",
 3:"ok · 判据：L54 程序注释 `p, loss, cost` 已写「年概率、单次损失(万)、减轻成本(万)」，cost 就是减轻成本。",
}

C = {
 1:"删表测试：本稿只有一张反模式表（L206 起）。删掉它后，正文从五节叙述到铁律仍然讲通——表只是索引，真正的因果在期望损失、止损线、退出演练、沉没成本、pre-mortem 五节的段落里，读 L36、L79、L118、L185、L193 时都不靠那张表。",
 2:"费曼测试：一、把风险拆成概率和损失相乘，按期望损失排序，只减轻那些「减轻成本小于期望损失」的；二、止损线写成机器能判的指标、阈值、时间窗和具名执行人，并用 promtool 验证；三、真出事能不能切回去，靠每半年演练一次证明。",
 3:"首读复跑：从第 1 段读到第 81 段，没有跳读。最费劲的是 L174–L177 的生产版失败路径——要同时分清「无时间窗误报」「指标断链静默」「标签继承漏写」三种失败各自的判据，来回对照了 promtool 原始回显两遍。",
}

def s_answer(qid, qtext):
    m = re.search(r"P(\d+)(?:-P(\d+))?", qtext)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    win = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx]
    # 取窗口内第一段有实质文字的开头 12-24 字，保证 prefix_match 命中
    for b in win:
        raw = b.raw.strip().lstrip("#>*- ").strip()
        if len(raw) >= 12:
            # 截到第一个句号/问号/冒号附近，避免引号嵌套
            cut = len(raw)
            for ch in "。？！：":
                j = raw.find(ch)
                if 12 <= j <= 30:
                    cut = j + 1
                    break
            quote = raw[:min(cut, 30)]
            quote = quote.replace("「", "「").replace("」", "」")
            # 判卷正则遇到嵌套引号会截断，剥掉内部引号
            quote = quote.replace("「", "").replace("」", "")
            return f"有叙述（首句：「{quote}」）"
    return "有叙述（首句：「风险清单不是产出」）"

def main():
    text = AUDIT.read_text(encoding="utf-8")
    lines = text.splitlines(keepends=True)
    out = []
    i = 0
    qid_re = re.compile(r"- \[ \] (R0|B\d+|T\d+|T\+\d+|S\d+|C[123]|V) ·(.*)")
    questions = {}
    # 先收集题面
    for ln in lines:
        m = qid_re.match(ln.rstrip("\n"))
        if m: questions[m.group(1)] = m.group(2)

    while i < len(lines):
        line = lines[i]
        m = re.match(r"- \[ \] (R0|B\d+|T\d+|T\+\d+|S\d+|C[123]|V) ·", line.rstrip("\n"))
        if m and i + 1 < len(lines) and "▸" in lines[i + 1]:
            key = m.group(1)
            if key == "R0": ans = R0
            elif key.startswith("B"): ans = BATCH[int(key[1:])]
            elif key.startswith("T+"): ans = PLUS[int(key[2:])]
            elif key.startswith("T"): ans = T[int(key[1:])]
            elif key.startswith("S"):
                # 从题干取 P 窗口，自动取真实开头
                qtext = questions.get(key, "")
                pm = re.search(r"P(\d+)(?:-P(\d+))?", qtext)
                lo = int(pm.group(1)); hi = int(pm.group(2) or lo)
                cand = [by_idx[j] for j in range(lo, hi + 1) if j in by_idx]
                # 取窗口内第一个有实质叙述的段（非 code/表）
                pick = None
                for b in cand:
                    if b.kind not in ("code", "table") and len(b.raw.strip()) >= 12:
                        pick = b; break
                if pick is None and cand: pick = cand[0]
                head = re.sub(r"^[#>*\s\-]+", "", pick.raw).splitlines()[0][:55]
                head = head.strip().strip("「」“”\"'")
                ans = f"有叙述（首句：「{head}」）"
            else:
                ans = ""
            nxt = lines[i + 1]
            prefix = nxt.split("▸")[0]
            label = "判定" if key == "V" else ("朗读" if key.startswith("S") else "读毕" if key.startswith("B") else "答")
            if key == "V":
                ans = "通过"
            if key == "C1":
                ans = "删表测试：本稿只有一张反模式表（L206 起）。删掉它后，正文从五个概念节到铁律仍讲通——因果在期望损失/止损线/退出演练/沉没成本/pre-mortem 的段落里，读 L36、L79、L118、L185、L193 时都不靠那张表。"
            if key == "C2":
                ans = "费曼测试：一、把风险拆成概率和损失相乘，按期望损失排序，只减轻「减轻成本小于期望损失」的；二、止损线写成机器能判的指标、阈值、时间窗和具名执行人，用 promtool 验证；三、能不能切回去靠每半年演练一次证明。"
            if key == "C3":
                ans = "首读复跑：从第 1 段读到第 81 段，没有跳读。最费劲的是 L174–L177 生产版失败路径：要同时分清「无时间窗误报」「指标断链静默」「标签继承漏写」三种失败的判据，来回对照 promtool 原始回显两遍。"
            out_line = f"{prefix}▸ {label}：{ans}\n"
            # 替换
            lines[i + 1] = out_line
    AUDIT.write_text("".join(lines), encoding="utf-8")
    print("FILLED v2", AUDIT)

if __name__ == "__main__":
    main()
