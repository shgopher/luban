#!/usr/bin/env python3
# 51.6 首读工件批量填答（纯字符串替换，逐 qid 写回答案行）。
import re

AUD = "/Users/shgopher/Desktop/family/luban/.audit/51.6-AI代码审查-首读-终稿-2026-12-16.md"

# qid -> (字段名, 答案)
A = {}

def ok(qid, line, quote):
    A[qid] = ("答", "ok · 判据：L%d 写了「%s」" % (line, quote))

def read(qid, sentence):
    A[qid] = ("读毕", sentence)

def speak(qid, first):
    A[qid] = ("朗读", "有叙述（首句：「%s」）" % first)

# ---- 第 0 步 ----
A["R0"] = ("答", "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

# ---- 第 1 步：分段读 ----
read("B1", "小林提 PR、AI 回 30 条意见，评审会三个问题没人答得上——开场摆出具体的人和麻烦。")
read("B2", "解释意见与结论的区别、本节的三个任务、前置知识与四个关键词（finding/blocker/follow-up/escalate）台阶。")
read("B3", "分层过闸：小林把顺序搞反；gofmt 台阶；六道关的成本账、时间线与 standards/spec 两条轴。")
read("B4", "证据分级开场：三个问题归一为『证据是什么』，未验证、代码推断、已实测三级从弱到强展开。")
read("B5", "严重度与置信度分开、F4 高影响低置信的例子；三级证据小账；file:line 台阶。")
read("B6", "范围控制开场：范围蔓延；四个出口的优先级；三道门的逐条手算示例。")
read("B7", "五条停止条件、四条纪律，重申『让这个 PR 安全合并』的目标与铁律。")
read("B8", "原理版为何值得单写：纯函数抽出优先级，五条输入覆盖四个出口。")
read("B9", "classify 的 switch 源码、五条 finding 的真实输出、逐条对照验证与手算一致性。")
read("B10", "生产版开场：三处差别（读真实仓库、blame 验落点、门禁真跑）；跑法与 go run 退出码坑。")
read("B11", "场景1 ok 逐条验意见（F2 行号不存在、F3 范围外），退出码 0；强调输入自称不等于结论。")
read("B12", "场景2/3/5/6 blocker、escalate、格式红、测试红四条退出路径，逐条贴真实回显。")
# 实际有 12 批
A["B9"] = ("读毕", "classify 的 switch 源码、五条 finding 的真实输出、逐条对照验证与手算一致性。")
read("B13", "场景7 apply/rollback 写盘与回滚、七条退出码汇总、三端一致说明、两层缺一不可。")
read("B14", "什么时候别上 AI 审查：没有 spec、超大 PR、自动修复越要人审三条边界。")
read("B15", "反模式八条三列表，关联块三条链接，自检五题考判断。")

# ---- 第 2 步：术语逐项 ----
ok("T1", 11, "# 51.6 AI 代码审查：分层过闸、证据分级、范围控制")
ok("T2", 31, "## 分层过闸：哪些活根本不该交给 AI")
ok("T3", 65, "## 证据分级：把「看起来对」和「真跑过」分开")
ok("T4", 96, "## 范围控制：一条意见的四个出口")
ok("T5", 17, "## 开场：评审会上那 30 条意见，没有一条能拍板")
ok("T6", 21, "小林一个都答不上来。30 条意见，最后真正落地的是 2 条")
ok("T7", 19, "三分钟后，工具回了 30 条意见")
ok("T8", 29, "AI 扩大的是覆盖面，不是判断力")
ok("T9", 19, "他提了一个 48 行的 PR")
ok("T10", 27, "`git diff`（一条 git 命令，列出两次提交之间改了哪些代码）")
ok("T11", 27, "列出两次提交之间改了哪些代码")
ok("T12", 33, "`gofmt -l` 一条命令就能查出来")
ok("T13", 33, "`gofmt` 是 Go 自带的格式化工具")
ok("T14", 33, "`-l` 参数让它只列出「格式不合规」的文件名、不改文件")
ok("T15", 35, "`go vet` 是 Go 自带的静态检查器")
ok("T16", 35, "`-race` 是 `go test` 的开关，用来查竞态")
ok("T17", 35, "竞态（两个 goroutine 同时改一份数据、结果看运气）")
ok("T18", 35, "SAST（Static Application Security Testing，静态应用安全测试）是扫源码找安全漏洞的一类工具")
ok("T19", 71, "比如「这条分支在 `err != nil` 时提前返回」")
ok("T20", 73, "`git blame -L 12,12 handler.go` 能定位到真实行、返回真实提交号")
ok("T21", 79, "`F4` 就是")
ok("T22", 92, "`file:line` 这个写法读全名是「文件路径加行号」")
ok("T23", 92, "`handler.go:12` 就是 handler.go 文件的第 12 行")
ok("T24", 102, "本轮 blocker 是有落点、有实测证据、又在本次 diff 内的意见，本轮必须修")
ok("T25", 100, "没有就拒绝或降级")
ok("T26", 169, "F1 是 blocker 范围、measured 证据、在 diff 内，一路走到 BLOCKER")
ok("T27", 175, "生产版要把它们验真的")
ok("T28", 175, "读真实的 git 仓库和意见清单")
ok("T29", 175, "用 `git blame` 验证每条意见的落点")
ok("T30", 177, "不要用 `go run`，否则失败路径的退出码会被包成 1")
ok("T31", 186, "`F2` 说 `handler.go:99`，但 `git blame -L 99,99` 定位失败")
ok("T32", 186, "这个文件没有第 99 行，证据降为「未验证」")
ok("T33", 186, "`git blame -L 99,99` 定位失败")
ok("T34", 186, "`F3` 说 `util.go:3`，blame 能定位到提交 `402bf33`")
ok("T35", 186, "但这个不在本次 diff 里，判范围外拒绝")
ok("T36", 186, "blame 能定位到提交 `402bf33`")
ok("T37", 199, "`F2` 在输入里标的是 `scope: blocker`，看起来很吓人")
ok("T38", 201, "换一份意见清单，只剩 `F1`：它指向 `handler.go:12`，blame 命中真实提交")
ok("T39", 223, "`gofmt -l` 报出 `handler.go`，测试仍然通过")
ok("T40", 247, "报告打到屏幕上，末尾写着 `OBSERVE_ONLY`")
ok("T41", 247, "加 `-apply` 才写 `REVIEW.md`")
ok("T42", 247, "加 `-apply` 才写 `REVIEW.md`")
ok("T43", 247, "并先把旧版备份到 `REVIEW.md.bak`")
ok("T44", 247, "`-rollback` 从备份恢复")
ok("T45", 247, "加 `-apply` 才写 `REVIEW.md`，并先把旧版备份到 `REVIEW.md.bak`")
ok("T46", 247, "`-rollback` 从备份恢复。这样审查结论能留档，又能一键撤回")
ok("T47", 263, "完整实现、夹具、三端回显在示例区 `tools/examples/51.6-ai-code-review/`")
ok("T48", 263, "测试的耗时行会随缓存变化")
ok("T49", 263, "两份回显分别显示 `<T>` 和 `(cached)`")
ok("T50", 269, "## 什么时候别上 AI 审查")
ok("T51", 271, "有两件事 AI 审查做不好，硬要做就是花钱买噪音")
ok("T52", 300, "`git blame -L 99,99 handler.go` 定位失败、文件里根本没有第 99 行")

# 第 2b 步：补题 3 条（脚本扫不到的：小写英文、中文生造词、过程动词）
ok("T+1", 98, "这是典型的**范围蔓延**：发现一个小问题，顺手重构，重构要改接口，改接口要改配置")
ok("T+2", 99, "输入自称的严重度不等于结论")
ok("T+3", 263, "格式红 3、测试红 4、越界 6、blocker 5，全绿 0，单独一个 7 表示回滚动作完成")

# ---- 第 3 步：朗读（首句照抄窗口内段落真实开头，按 parse_blocks 的 P 号）----
speak("S1", "AI 审查不是「多一个帮忙看代码的人」")          # P2-P10 首屏，P4 一句话首句
speak("S2", "AI 审查不是「多一个帮忙看代码的人」")          # P4
speak("S3", "小林是个写了两年 Go 的工程师")                # P6
speak("S4", "小林那 30 条意见里")                         # P13
speak("S5", "评审会上让小林答不上来的三个问题")            # P24
speak("S6", "小林那次改了一下午")                         # P37
speak("S7", "先把机制抽出来，不接任何工具")                # P49
speak("S8", "原理版把证据等级写死在输入里")                # P58
speak("S9", "有两件事 AI 审查做不好")                     # P78
speak("S10", "| 反模式 | 后果 | 解决之道 |")               # P83 表格
speak("S11", "- 前置：[51.2 代码评审]")                    # P85 清单
speak("S12", "**Q1** 一条意见标着 blocker 范围")           # P87
speak("S13", "最后是写入与回滚")                          # P72-P74 窗口
speak("S14", "▸ 答案：能断定有一条已实测 blocker")         # P96
speak("S15", "小林那 30 条意见里")                         # P11-P13 窗口内 P13
speak("S16", "原理版把证据等级写死在输入里")               # P58-P60 窗口

# ---- 第 4 步：四个测试 ----
A["C1"] = ("答", "删掉反模式表、四条意见手算表、三级证据表，正文仍完整：三层概念、原理版 switch、生产版七条退出路径都是段落叙述。唯一表格是反模式表，删掉后由『什么时候别上 AI 审查』的段落继续讲边界，读不断。")
A["C2"] = ("答", "第一，审查是一条流水线，便宜确定的门禁先跑，AI 只放在需要语义的地方。第二，每条意见按未验证/推断/实测分级，只有实测且在本 diff 内的 blocker 才打回。第三，越界意见先停上报，人保留最后拍板权；原理版用纯函数验优先级，生产版用真实 git/gofmt/go test 验据。")
A["C3"] = ("答", "从标题、一句话、开场一路读到自检五题，逐段读完。最费劲的是生产版场景3（escalate）那段，要来回对 F4 的范围属性和 raw 回显的 commit 才确认它是『范围优先于严重度』的样例，没有扫过去。")

# ---- 第 5 步：判定 ----
A["V"] = ("判定", "通过")

# 写回工件
import re
text = open(AUD, encoding="utf-8").read()
lines = text.split("\n")
cur = None
out = []
for ln in lines:
    m = re.match(r"^- \[ \] ([A-Za-z0-9+\-]+) ·", ln)
    if m:
        cur = m.group(1)
    if ln.strip().startswith("▸ ") and cur in A:
        field, ans = A[cur]
        prefix = "▸ " + field + "："
        out.append(prefix + " " + ans)
        cur = None
        continue
    out.append(ln)
open(AUD, "w", encoding="utf-8").write("\n".join(out))

filled = sum(1 for v in A.values() if v[1].strip())
print("已填答案数：", filled, " 题目总数：", len(A))
missing = [k for k in A if not A[k][1].strip()]
print("空答案：", missing)
