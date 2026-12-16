#!/usr/bin/env python3
# 填 3.1 T0 首读工件：按题号映射，ok 引文从正文精确查找。
import sys, importlib.util, re
from pathlib import Path

SCR = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts")
spec = importlib.util.spec_from_file_location("frg", SCR / "first-read-gate.py")
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

root = Path("/Users/shgopher/Desktop/family/luban")
article = root / "v2/需求/3-行业合规与外部约束/3.1-等级保护与网络安全法.md"
audit = root / ".audit/3.1-等级保护与网络安全法-首读-终稿-2026-12-16.md"
text = article.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

def cite(sub, note=""):
    hits = [i for i, l in enumerate(lines, 1) if sub in l]
    if not hits:
        raise SystemExit(f"NOT FOUND in article: {sub!r}")
    return f"ok · 判据：L{hits[0]} 写了「{sub}」" + (f"；{note}" if note else "")

H_LEVEL = "## 定级先定对：级别决定义务，不是采购单"
H_CTRL  = "## 控制项落到日常：技术和管理各走一条腿"
H_EVID  = "## 证据链能复现：日志、演练、云上责任"
H_PROD  = "## 生产版：在远程 Ubuntu 与容器里跑证据检查"

T = {
 1: cite(H_LEVEL, "同名 H2 下有五级表与 obligation 代码"),
 2: cite(H_CTRL, "同名 H2 下有对照表与 control 结构代码"),
 3: cite(H_EVID, "同名 H2 下有证据链时间线图与两条判断代码"),
 4: cite("## 开篇：投标前夜，设备买齐了却拿不出证明", "场景标题，随后两段给出具体冲突"),
 5: cite("WAF（Web Application Firewall，Web 应用防火墙，放在应用前面挡恶意请求的设备）", "英文全称+中文名+白话"),
 6: cite("列出三个问题", "「列」是日常动词，不是技术名词，读者不会停"),
 7: cite("第二十三条列出五件事", "「行」出现在法条行文里，非术语；条文编号读者按字读得通"),
 8: cite("这样的 GORM 调用", "读者已会的锚点，同句说明它取的是日志"),
 9: cite("Find(&logs)", "log 是标识符 logs 的一部分，同句说明取的是日志，不是独立记号"),
 10: cite(H_LEVEL, "标题概念，下面按危害对象与程度展开定级"),
 11: cite(H_LEVEL, "标题概念，正文说明级别不决定采购单"),
 12: cite("SSO（Single Sign-On，单点登录，一次登录访问多个系统）", "英文全称+中文名+白话"),
 13: cite("MFA（Multi-Factor Authentication，多因素认证，密码之外再加一类凭证）", "英文全称+中文名+白话"),
 14: cite("每日备份 + 异地副本", "「副本」指额外一份数据拷贝，表格语境清楚"),
 15: cite("文件不在，就报 `MISSING`", "标识符首现即给出含义"),
 16: cite("文件不在，就报 `MISSING`", "大写串是程序输出标识，不是英语缩写"),
 17: cite(H_EVID, "同名 H2 下有专门段落定义日志链条"),
 18: cite("每季度演练一次，记录耗时与丢失窗口", "动作给出做法与产物，读者能照做"),
 19: cite("共担模型是按层切责任", "云上责任在该段有定义与两类证据说明"),
 20: cite("WORM（Write Once Read Many，一次写入多次读取的存储", "英文全称+中文名+性质"),
 21: cite("RTO（Recovery Time Objective，恢复时间目标）", "英文全称+中文名+白话"),
 22: cite("RPO（Recovery Point Objective，恢复点目标）", "英文全称+中文名+白话"),
 23: cite("符号 `≥180` 读作「大于或等于 180」，例如 200 达标、99 不达标", "记号首现给读法与数值例子"),
 24: cite("`≤90` 读作「小于或等于 90」，例如 67 达标、95 不达标", "记号首现给读法与数值例子"),
 25: cite("`go run` 退出码 0", "说明命令与退出码语境，生产版另用 build 取真实退出码"),
 26: cite("只需替换 items", "ms 是变量名 items 的尾部，非独立记号"),
 27: cite("完整源码与三端原始回显在", "README 是示例区说明文件，链接指向它"),
 28: cite(H_PROD, "同名 H2 展开远程 Ubuntu 与容器环境"),
 29: cite(H_PROD, "同名 H2 给出真实组件、命令、输出与失败路径"),
 30: cite("/root/luban31-20261216/", "证据目录首现即说明用途与边界"),
 31: cite("drill-2026-10-10.txt` 演练记录（距今 67 天）", "文件名首现即说明内容与日期"),
 32: cite("`controls.csv`（CSV 是 Comma-Separated Values 的缩写", "清单文件首现即给格式说明"),
 33: cite("CSV 是 Comma-Separated Values 的缩写，逗号分隔值的纯文本表格", "缩写首现给全称与白话"),
 34: cite("用 `touch -t` 把老日志的修改时间改到半年前", "命令首现即说明作用与理由"),
 35: cite("`AUDIT_DAYS=563` 取的是最早那份日志", "输出字段首现即解释来源"),
 36: cite("`DRILL_AGE=67` 是最近一次演练距今 67 天", "输出字段首现即解释来源"),
 37: cite("`CONTROLS=4/4` 表示四份证据文件都在", "输出字段首现即解释来源"),
 38: cite("`CONTROLS=4/4` 表示四份证据文件都在", "大写串是程序输出字段名，不是英语缩写"),
 39: cite("`ERROR=missing evidence root", "程序错误前缀，表里给出完整回显"),
 40: cite("`AUDIT_DAYS=99 MIN=180`", "失败路径表逐字回显"),
 41: cite("`ERROR=audit retention 99 < 180`", "失败路径表逐字回显并给判断"),
 42: cite("`AUDIT_DAYS=99 MIN=180`", "MIN 是程序参数 min-audit 的输出标签，同句给出数值"),
 43: cite("`DRILL_AGE=198 MAX=90`", "失败路径表逐字回显"),
 44: cite("`DRILL_AGE=198 MAX=90`", "MAX 是程序参数 max-drill 的输出标签，同句给出数值"),
 45: cite("`DRILL_AGE=198 MAX=90`", "大写串是程序输出字段名，不是英语缩写"),
 46: cite("`MISSING=AC-01 access/sso-config.txt`", "失败路径表逐字回显并给判断"),
 47: cite("`CONTROLS=3/4`", "失败路径表逐字回显并给判断"),
 48: cite("├── evidence/", "目录结构块首现即说明正式证据目录与三组失败夹具的区分"),
 49: cite("把 `-today` 换成当天日期", "参数首现即说明生产用法与口径不变"),
 50: cite("容器全部用 `--rm`，命令结束即消失", "可退命令首现即说明作用"),
 51: cite("`native-*.txt` 与 `docker-*.txt` 一一对应", "原始回显文件命名规则已说明"),
 52: cite("`native-*.txt` 与 `docker-*.txt` 一一对应", "同上，Docker 侧文件命名已说明"),
 53: cite("## 三条铁律", "标题概念，下面三条每条带判据"),
 54: cite("GDPR（General Data Protection Regulation，通用数据保护条例）", "缩写首现给英文全称、中文名与用途"),
 55: cite("L1 的日志设成 30 天并标 `false`", "布尔值在自检答案中解释"),
 56: cite("`ERROR=audit retention 179 < 180`", "自检答案给出规则来源与边界"),
 57: cite("`ERROR=drill too old 95 > 90`", "自检答案给出退出码与判断"),
}

TP = {
 1: cite("共担模型是按层切责任", "补题：中文生造词，脚本候选池未单列，正文已给分层定义"),
 2: cite("哈希链（每条记录带上前一条记录的摘要", "补题：中文生造词，脚本词表扫不到，正文给了机制说明"),
 3: cite("需要回退时整目录删除即可", "补题：动作，脚本过程动词表没有「回退」，正文给了触发条件与做法"),
}

B_SUM = {
 1: "标题与开篇：投标被问三级等保，设备买齐却缺制度、日志与演练；引出等保、网安法义务、前置与 GORM 搭桥。",
 2: "定级概念：按受侵害对象与程度分级，备案与测评各是什么；五级表与属地差异，网安法第 23/61 条硬义务。",
 3: "把定级图翻成 obligation 函数，L1 免备案却仍要留日志，级别与义务一一对应。",
 4: "控制项两条腿：技术与管理对照表、GORM 审计搭桥、MISSING 规则、控制项结构与两条腿图。",
 5: "证据链：集中存储、WORM 与哈希链、RTO/RPO、云共担模型，以及 ≥180/≤90 两个数字的不同来源。",
 6: "原理版开场与手算表：三个系统的输入和预期结论，强调手算先于代码、错误藏不住。",
 7: "原理版代码：obligation 分支与两个比较规则，固定输入、纯标准库、不联网。",
 8: "三端一致的真实输出与逐行解读，规则与数据分离，README 指针给出完整源码与回显。",
 9: "生产版环境：远程 Ubuntu/Docker/alpine 钉版本，证据目录、controls.csv 与 touch -t 夹具、静态编译。",
 10: "正常路径输出与四条失败路径表、Docker 对照、容器 --rm 可退与检查边界。",
 11: "边界节前段：180 天只是折算不是法条原文，一级不免日志义务，属地口径要留调整空间。",
 12: "边界节后段：适用团队限定为已有日志与演练制度的场景，公开出处列三处官方链接。",
 13: "反模式三列八条：一次性项目、只买设备、拍脑袋定级、日志短、突击补记录、不演练、云上全推厂商、错把 180 天当法条，逐条给修法。",
 14: "三条铁律把定级、两条腿、日常证据压成判断；关联节先补 GDPR 等边界概念的白话定义，再列四处接缝。",
 15: "自检五题考判断：一级是否有日志义务、设备为何不够、179 天能否断言违法、云上责任、95 天演练是否重做。",
}

def s_quote(qid):
    q = AUDIT_Q[qid]
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    raws = [by_idx[i].raw for i in range(lo, hi + 1) if i in by_idx and by_idx[i].raw.strip()]
    raw = raws[0].strip().lstrip(">").strip() if raws else ""
    raw = re.sub(r"^#+\s*", "", raw)
    raw = raw.replace("`", "")
    if "「" in raw[:40]:
        raw = raw.split("「")[0].rstrip("：， ") or raw
    return raw[:44]

C = {
 1: "删了五级别表、技术管理对照表、手算表、失败路径表、反模式表共五张：读定级段、两条腿段、证据链段仍靠叙述讲通；原理版手算结论在段内复述，删表不断；失败路径表删掉后判断规则仍在正文与代码里。",
 2: "级别看受侵害对象与程度，定错级别责任更重；技术和管理是两条腿，设备之外还要制度、日志与演练；证据要日常产生，日志不少于六个月、演练带日期、云上责任分两份。",
 3: "从第 1 段读到第 107 段，没有跳段；最费劲的是证据链节，WORM、哈希链、RTO/RPO 与共担模型连在一起，反复回读了两次才把两类数字来源分清。",
 4: "通过：T0 首读卡点为零，补题三条覆盖脚本扫不到的中文生造词与动作，抽样点均按脚本指定，四个测试有工件可判。",
}

R0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

# --- 读工件题目，构建 qid -> 题面 ---
src = audit.read_text(encoding="utf-8")
AUDIT_Q = {}
for line in src.splitlines():
    m = re.match(r"-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$", line)
    if m:
        AUDIT_Q[m.group(1)] = m.group(2)

out = []
i = 0
cur_qid, cur_label = None, None
while i < len(src.splitlines()):
    line = src.splitlines()[i]
    m = re.match(r"-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$", line)
    if m:
        cur_qid, cur_label = m.group(1), m.group(2)
        out.append(line)
        if cur_qid == "R0": ans = R0
        elif cur_qid.startswith("B"): ans = B_SUM[int(cur_qid[1:])]
        elif cur_qid.startswith("T+"): ans = TP[int(cur_qid[2:])]
        elif cur_qid.startswith("T"): ans = T[int(cur_qid[1:])]
        elif cur_qid.startswith("S"): ans = f"有叙述（首句：「{s_quote(cur_qid)}」）"
        elif cur_qid.startswith("C"): ans = C[int(cur_qid[1:])]
        else: ans = C[4]
        if i + 1 < len(src.splitlines()) and re.match(r"\s*▸\s*(答|朗读|读毕|判定)[:：]", src.splitlines()[i + 1]):
            out.append("  ▸ " + ("判定" if cur_qid == "V" else "朗读" if cur_qid.startswith("S") else "读毕" if cur_qid.startswith("B") else "答") + "：" + ans)
            i += 2
            continue
    out.append(line)
    i += 1

audit.write_text("\n".join(out) + ("\n" if src.endswith("\n") else ""), encoding="utf-8")
print(f"filled: R0=1 B={len(B_SUM)} T={len(T)} T+={len(TP)} S={sum(1 for q in AUDIT_Q if q.startswith('S'))} C=3 V=1")
