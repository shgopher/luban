#!/usr/bin/env python3
"""填写 13.1 首读审计工件；只写答案，不改题目。"""
import re
from pathlib import Path

AUDIT = Path("/Users/shgopher/Desktop/family/luban/.audit/13.1-WAF-首读-终稿-2026-12-14.md")

T = {
1: "ok · 判据：L11 写出 WAF 与 Web Application Firewall，L23 解释为应用前面的检查点。",
2: "ok · 判据：L23 写明 WAF 输入一次 HTTP 请求、输出放行/记录/403。",
3: "ok · 判据：L113 展开 Open Web Application Security Project 并说明它给 CRS 这套规则集。",
4: "ok · 判据：L113 展开 Core Rule Set，说明每条命中加分、超阈值才阻断。",
5: "ok · 判据：L17 标题点出正常搜索被拦，L19 给出 O'Reilly 返回 403 的评审场景。",
6: "ok · 判据：L19 用 O'Reilly 作作者名示例，L68 手算它含单引号被朴素规则误拦。",
7: "ok · 判据：L33 定义 XSS 时给出 <script>alert(1)</script> 这个最小载荷。",
8: "ok · 判据：L33 展开 Cross-Site Scripting 并说明浏览器会执行塞进页面的脚本。",
9: "ok · 判据：L23 把「放行」列为 WAF 三种输出之一，L72 表里 TN 写明良性放行。",
10: "ok · 判据：L23 展开 Distributed Denial of Service，说明海量请求占满带宽时 WAF 没机会工作。",
11: "ok · 判据：L29 明说只需 Go 基础与一点 GORM，未用过中间件也会当场解释。",
12: "ok · 判据：L29 直接回答读这节只要 Go 基础与 GORM 调用。",
13: "ok · 判据：L29 说明 GORM 只需一点，L31 用 db.Where 搭桥到 SQL。",
14: "ok · 判据：L31 把 SELECT * FROM orders WHERE id = 1 对应到 db.Where(\"id = ?\")。",
15: "ok · 判据：L31 解释 SELECT 是查询、WHERE 是条件，合起来取满足条件的行。",
16: "ok · 判据：L31 写明 OR 1=1 让条件永远成立，因此整张表被读出。",
17: "ok · 判据：L31 给出 SELECT 的中文名「查询」和所在 SQL 例子。",
18: "ok · 判据：L31 给出 WHERE 的中文名「条件」并解释取满足条件的行。",
19: "ok · 判据：L33 说明 .. 表示上一级目录，../../etc/passwd 是路径穿越载荷。",
20: "ok · 判据：L33 在 XSS 定义里说页面原样显示脚本时浏览器执行，页面指网页。",
21: "ok · 判据：L37 讲请求在 TLS 终结后经 WAF 规范化、匹配、动作，才到后端。",
22: "ok · 判据：L37 说明 WAF 在 TLS 终结之后、后端之前这一层，L44 给出一行顺序。",
23: "ok · 判据：L53 以 %3CScRiPt%3E 手算三步，最后统一小写得到 <script> 再匹配。",
24: "ok · 判据：L21 定义误报是良性被当成攻击拦下，L51 给出 FP=1 例子。",
25: "ok · 判据：L21 定义漏报是攻击被放行，L51 给出 FN 账名。",
26: "ok · 判据：L53 写明 URL 编码把特殊字符写成 %3C 这种形式并还原成 <。",
27: "ok · 判据：L53 展开 HyperText Markup Language 并说明实体编码把 < 写成 &lt;。",
28: "ok · 判据：L62 说单引号旁要有 or、union、-- 这类 SQL 关键字才值得拦。",
29: "ok · 判据：L62 用 1' OR 1=1 说明引号加关键字才判可疑。",
30: "ok · 判据：L66 固定 B1 到 B4 为 4 条良性请求。",
31: "ok · 判据：L66 固定 A1 到 A4 为 4 条攻击请求。",
32: "ok · 判据：L66 把包含 '、<script、../ 列为第一版三条朴素规则。",
33: "ok · 判据：L68 手算 <ScRiPt> 因大小写对不上而漏过。",
34: "ok · 判据：L68 手算 A3 的 ../../etc/passwd 被第一版规则拦对。",
35: "ok · 判据：L72 表头写明 TP/FP/FN/TN 四列各自数什么。",
36: "ok · 判据：L98 解释 go vet 是 Go 静态检查命令，并给出两端无输出的结果。",
37: "ok · 判据：L113 说同一组请求打到真实组件，L115 定义观察模式与阻断模式。",
38: "ok · 判据：L115 给出先观察后阻断的开关，L197 给出按命中治理的动作。",
39: "ok · 判据：L115 写明 On 是阻断模式、按规则返回 403。",
40: "ok · 判据：L122 说明 nginx:1.27.5-alpine 是轻量后端，任何请求返回 200/404。",
41: "ok · 判据：L125 说明 DetectionOnly + naive.conf 是观察组。",
42: "ok · 判据：L125 说明 On + tuned.conf 是治理后阻断组。",
43: "ok · 判据：L125 说明 probe.sh 发 8 个固定请求并从审计日志抽规则号。",
44: "ok · 判据：L125 说明 Host: waf.luban.test 用来避开数字 IP 协议告警。",
45: "ok · 判据：L129 说观察模式先记录，看冤枉了谁、漏了谁，不急着拦。",
46: "ok · 判据：L129 说明这时所有请求返回 200，用户正常用，日志先告诉我们哪里会出事。",
47: "ok · 判据：L163 说切到 On 后 B1 从记录变成 403，误报立刻变成事故。",
48: "ok · 判据：L163 说明 B1 作者名搜索失败、四条攻击被拦的对照结果。",
49: "ok · 判据：L173 给出该 sha1 作为阻断态两端回显指纹，L98 解释 sha1 是文件摘要算法。",
50: "ok · 判据：L193 说明 ZZZ-900-naive.conf 是排在 CRS 阻断规则之后的自定义规则文件。",
51: "ok · 判据：L193 把文件名里的 REQUEST 解释为「请求」。",
52: "ok · 判据：L193 把文件名里的 EVALUATION 解释为「判定」。",
53: "ok · 判据：L226 解释 B1 回到 200、四条攻击仍 403，即误报治理后的收敛。",
54: "ok · 判据：L226 说 B1 回到 200，因此「回来」指误报请求恢复放行。",
55: "ok · 判据：L197 说明观察日志指向 990001 后下线它，改用解码加上下文规则。",
56: "ok · 判据：L207 给出该 sha1 作为治理态两端回显指纹，L98 说明 sha1 是摘要算法。",
57: "ok · 判据：L230 写明误杀是 B1 返回 403 且 rules=990001。",
58: "ok · 判据：L252 说明 WAF 只看请求内容，看不到带宽与业务语义。",
59: "ok · 判据：L267 说明三条是上面回显里能找到对应行的最重要判断。",
60: "ok · 判据：L286 说 GORM 继续用 db.Where(\"id = ?\", id)，WAF 只做外层纵深。",
}

TP = {
1: ("P51 L51 · 小写英文「payload」", "ok · 判据：L51 解释 payload 是攻击者真正塞进请求里的那段内容。"),
2: ("P115 L115 · 小写英文「DetectionOnly」", "ok · 判据：L115 写明 DetectionOnly 只记日志不阻断、返回 200。"),
3: ("P122 L122 · 小写英文「alpine」", "ok · 判据：L122 说明 alpine 后缀代表基于 Alpine Linux 的轻量镜像。"),
}

B = {
1: "用评审中的误杀与漏报开场，说明 WAF 是什么、不管什么。",
2: "从 GORM 与 SQL 搭桥，给出 TLS 终结后 WAF 的检查位置图。",
3: "结账载荷、误报漏报、规范化三步与上下文判定。",
4: "固定 8 条请求，用三档规则手算 FP 与 FN 的变化。",
5: "原理版 Go 输出对账，再铺垫生产组件、模式与版本表。",
6: "观察态先记录误报和绕过，切到阻断态看到 B1 误杀。",
7: "解释阻断日志缺少自定义规则号的原因，并给出治理动作。",
8: "治理后 B1 恢复、攻击仍拦，列出失败路径与回退回显。",
9: "划清 DDoS 与业务逻辑的边界，收束三条铁律。",
10: "铁律后半、反模式三列与关联索引，给出可执行改法。",
11: "自检 Q1-Q4 考误报、解码、大小写绕过和规则顺序判断。",
12: "自检 Q5-Q7 考边界、回退代价与参数化查询分工。",
}

S = {
1: "有叙述（首句：「典型场景：周五下午的上线评审，安全同事说」）",
2: "有叙述（首句：「这节用 8 条请求把 WAF 的误报与漏报算成三笔账」）",
3: "有叙述（首句：「典型场景：周五下午的上线评审」）",
4: "有叙述（首句：「读这节需要 Go 基础语法和一点点 GORM」）",
5: "有叙述（首句：「先把位置摆清楚，后面的误报和漏报才有落点」）",
6: "有叙述（首句：「图里每个箭头都有名字，先在这里一次讲完」）",
7: "有叙述（首句：「先把输入固定成 8 条」）",
8: "有叙述（首句：「原理版回答「它怎么动」，上线还要回答「真实产品里怎么接」」）",
9: "有叙述（首句：「到这里容易生出一个危险的结论」）",
10: "有叙述（首句：「认清边界之后，再把最不能忘的三条收成一句一句的判断」）",
11: "有叙述（首句：「见过太多「配置贴上去就算上线」的收尾」）",
12: "有叙述（首句：「把上面用到几处引用收在这里」）",
13: "有叙述（首句：「某条 WAF 规则把」）",
14: "有叙述（首句：「SQL（Structured Query Language，结构化查询语言）是查数据库的语言」）",
15: "有叙述（首句：「已经用了 GORM 的参数化查询，还需要 WAF 吗」）",
16: "有叙述（首句：「这里的规则是教学模型，不是生产规则」）",
17: "有叙述（首句：「版本固定才有对账意义，配置与用途如下」）",
}

C = {
1: "删了原理版三笔账表、生产版本表、边界表、反模式表；手算段与三态回显仍讲得通，边界结论在 L252 和 L263 有叙述，没有断点。",
2: "WAF 是应用前的请求检查点。先用 8 条请求看清误报和漏报，再决定规则怎么改。上线先观察记日志，按命中治理后再阻断，带宽与业务漏洞交给别的层。",
3: "从第 1 段读到第 96 段；P22 规范化三步与 P54 规则顺序最费劲，S14 术语最密集段逐词读过，没有扫过去的段。",
}

text = AUDIT.read_text(encoding="utf-8")
lines = text.splitlines()

def set_answer(qid, value, field):
    pat = re.compile(rf"^(- \[ \] {re.escape(qid)}\b.*)$")
    for i, line in enumerate(lines):
        if pat.match(line):
            for j in range(i + 1, min(i + 5, len(lines))):
                m = re.match(rf"^\s*▸\s*{field}[:：]\s*$", lines[j])
                if m:
                    lines[j] = f"  ▸ {field}：{value}"
                    return
            raise RuntimeError(f"no answer slot for {qid}")
    raise RuntimeError(f"no question {qid}")

set_answer("R0", "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。", "答")
for k, v in B.items():
    set_answer(f"B{k}", v, "读毕")
for k, v in T.items():
    set_answer(f"T{k}", v, "答")
for k, (question, ans) in TP.items():
    pat = re.compile(rf"^- \[ \] T\+{k} · .*$")
    for i, line in enumerate(lines):
        if pat.match(line):
            lines[i] = f"- [ ] T+{k} · {question}"
            break
    else:
        raise RuntimeError(f"no T+{k}")
    set_answer(f"T+{k}", ans, "答")
for k, v in S.items():
    set_answer(f"S{k}", v, "朗读")
for k, v in C.items():
    set_answer(f"C{k}", v, "答")
set_answer("V", "通过", "判定")

AUDIT.write_text("\n".join(lines) + "\n", encoding="utf-8")
print(f"filled {len(T) + len(TP) + len(B) + len(S) + len(C) + 2} answers")
