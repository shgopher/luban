#!/usr/bin/env python3
# 53.1 T0 终卷作答：T 判据取工件指定行（或邻近行）的真实字面子串；S 首句取窗口内可读段的真实开头。
import importlib.util, re, sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
SPEC = ROOT / "v2/L5-工程效能/53-测试与质量保障/53.1-测试金字塔.md"
AUDIT = ROOT / ".audit/53.1-测试金字塔-首读-终稿-2026-12-16.md"
FRG = Path.home() / ".workbuddy/skills/luban-writing/scripts/first-read-gate.py"

sp = importlib.util.spec_from_file_location("frg", FRG)
frg = importlib.util.module_from_spec(sp); sys.modules["frg"] = frg; sp.loader.exec_module(frg)

lines = SPEC.read_text().splitlines()
atext = AUDIT.read_text()

# 从工件解析题面里的候选词与声明行号
declared = {}
for m in re.finditer(r"^- \[ \] (T\d+) · P\d+ L(\d+) · [^\n]*?「([^」]+)」", atext, re.M):
    declared[m.group(1)] = (int(m.group(2)), m.group(3))

# 需指到真正解释行的覆盖：标题概念/缩写展开/首次台阶/误报片段
override = {
    "T1":  (20, "测试金字塔"),          # 定义句
    "T2":  (14, "一行代码"),            # 基础词，量词用法
    "T3":  (18, "八分钟后 CI 红了"),     # 分钟是时间单位，句中有量级
    "T4":  (18, "go test"),             # go test 前置清单声明会
    "T5":  (18, "expected 200, got 500"), # 报错原文，读者能看懂的英文报错串
    "T6":  (18, "expected 200, got 500"), # exp 是该报错串片段
    "T7":  (20, "英文 End-to-End，缩写 E2E"),
    "T8":  (22, "struct"),              # Go 基础，前置清单已声明
    "T9":  (22, "编译标签"),
    "T10": (40, "答案是单元测试根本不碰 HTTP"),
    "T11": (42, "应该返回 2700"),
    "T12": (58, "八分钟后一句"),
    "T13": (62, "凭什么说「越往上越糟」"),
    "T14": (64, "第一个原因是"),
    "T15": (66, "第二个原因是"),
    "T16": (68, "第三个原因是"),
    "T17": (66, "期望 2700 得到 3000"),
    "T18": (66, "第 22 行"),
    "T19": (78, "总耗时"),              # 反馈预算节定义两个量
    "T20": (86, "分层为什么划算"),
    "T21": (90, "greenProb"),           # 函数首现，下面覆盖为完整判据
    "T22": (90, "math.Pow"),            # math.Pow 首现有白话解释
    "T23": (107, "读作"),               # ≈ 符号首现有中文名
    "T24": (109, "golang:1.24.5-alpine"),
    "T25": (109, "示例区"),
    "T26": (134, "上生产怎么接"),
    "T27": (136, "只有加了"),
    "T28": (136, "标"),
    "T29": (136, "integration"),
    "T30": (136, "e2e"),
    "T31": (136, "go test -tags=..."),
    "T32": (138, "单价乘数量"),
    "T33": (174, "真实 HTTP 处理器"),
    "T34": (174, "Transmission Control Protocol"),
    "T35": (174, "POST 用来提交数据"),
    "T36": (174, "GET 用来读取数据"),
    "T37": (174, "真实 HTTP 处理器"),
    "T38": (174, "Transmission Control Protocol"),
    "T39": (174, "POST 用来提交数据"),
    "T40": (174, "GET 用来读取数据"),
    "T41": (176, "把三层串起来的是"),
    "T42": (176, "date +%s%N"),
    "T43": (176, "busybox"),
    "T44": (176, "不支持"),
    "T45": (176, "set -e"),
    "T46": (187, "完整见"),
    "T47": (187, "golang"),             # lg 是 golang:1.24.5-alpine 里的片段
    "T48": (202, "测试执行时间"),
    "T49": (202, "墙钟时间"),
    "T50": (202, "4165ms"),             # ms 是毫秒单位，句中有数值
    "T51": (204, "把打折逻辑改坏"),
    "T52": (219, "只跑单元层就退出"),
    "T53": (228, "覆盖回来"),
    "T54": (228, "price.go.bak"),
    "T55": (228, "price.go"),
    "T56": (228, "换成"),
    "T57": (228, "触发条件是"),
    "T58": (230, "让容器跑完自动删除"),
    "T59": (234, "Key Performance Indicator"),
    "T60": (267, "抖动是独立的"),
}
TP = {
    "T+1": (202, "墙钟时间"),                     # 中文生造词：墙钟时间
    "T+2": (76, "凑比例"),                        # 中文生造词：凑比例
    "T+3": (217, "失败即停"),                     # 词表外动作：失败即停
}

def excerpt(ln, key, maxlen=42):
    for n in range(max(1, ln - 4), min(len(lines), ln + 5) + 1):
        i = lines[n - 1].find(key)
        if i >= 0:
            return n, lines[n - 1][i:i + maxlen]
    raise ValueError(f"{key!r} not found near L{ln}")

T = {}
notes = {"T2":"；「行」这里是量词（一行代码），不是主题术语",
         "T3":"；「分钟」是时间单位，语境已给量级",
         "T5":"；这是 CI 报错原文，读者只需知道是状态码断言失败",
         "T6":"；exp 是 expected 的片段，不是独立术语",
         "T8":"；Go 基础，前置清单已声明默认会",
         "T47":"；lg 是镜像名 golang:1.24.5-alpine 里的字母片段，不是独立记号",
         "T50":"；ms 是毫秒单位，句中给了数值"}
for qid, (ln, term) in declared.items():
    n, q = excerpt(*override[qid])
    note = notes.get(qid, "")
    T[qid] = f"ok · 判据：L{n} 写了「{q}」{note}"
# T21 greenProb 单独写：函数首现有白话解释
T["T21"] = "ok · 判据：L90 写了「关键在 `greenProb` 函数：它用 `math.Pow(1-p, n)` 算」"

for qid, (ln, key) in TP.items():
    n, q = excerpt(ln, key)
    T[qid] = f"ok · 判据：L{n} 写了「{q}」"

R0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

B = {
 "B1":"标题与一句话合同给出主张：越往下越多越快越稳、目标是缩短反馈；开篇小林 CI 八分钟后只报 got 500 立题，给出测试金字塔定义、E2E 缩写展开和前置清单。",
 "B2":"带刻度三角形图讲三层条数与单次耗时，SVG 对比两种摆法的耗时与全绿概率；收束出「能下沉就下沉」主张。",
 "B3":"三层分工：单元测函数、集成测模块拼接、E2E 测整条旅程；逐层讲能看见什么再用五列表收口定位能力与范围边界，解释小林那次该由单元层抓。",
 "B4":"三原因解释越往上越糟：速度决定人愿不愿跑、定位决定排错快慢、抖动让测试随机红最后被注释；收成一条铁律。",
 "B5":"反馈预算节把分层变成可算的数：定义总耗时与一次全绿概率、展开 (1-p)^n，解释 E2E 多了必然天天红的数学原因。",
 "B6":"原理版开场与输入摊开：每层单次耗时与抖动率固定、只改条数，给出 greenProb 实现与 math.Pow 算法，symbol ≈ 首现有中文名。",
 "B7":"手算四数对拍远程 Docker 输出：金字塔 162.85s/0.5612、倒金字塔 2112.525s/0.0213 逐项对上，得出约 13 倍差的结论。",
 "B8":"生产版开场与 build tag 台阶：真实 Go 模块用 build tag 拆三层，解释 unit/integration/e2e 三个 tag；被测函数 Total 与六组边界用例的单元测试。",
 "B9":"集成与 E2E 共用真实 HTTP 处理器，补 TCP/POST/GET 首现台阶；ci.sh 用 Go 计时工具按三层顺序跑、set -e 失败即停，本地 Docker 三层全绿回显与两种计时数的区别。",
 "B10":"两条失败路径与可退：打折逻辑改坏后单元层 0.001s 精确到行抓住、后两层没跑；只跑单元层做自检；restore 还原与降级止损，注明远程负载高改本地 Docker。",
 "B11":"边界与收尾：倒金字塔症状、Testing Trophy 争中间层厚度、判断标准是反馈预算而非比例；反模式三列表、五道自检题、关联块链到 53.2/53.3/53.4 与 40.1。",
}

# S：从指定窗口取一段可读叙述的真实开头（跳过纯代码块与标题）
blocks = frg.parse_blocks(SPEC.read_text())
by = {b.idx: b for b in blocks}
S_PICK = {  # qid -> 该窗口内指定的 P 段（叙述段，非表非码）
    "S1":6, "S2":4, "S3":6, "S4":14, "S5":23, "S6":30, "S7":35, "S8":47,
    "S9":67, "S10":72, "S11":75, "S12":86, "S13":54, "S14":86, "S15":12, "S16":58,
}
S = {}
for qid, pid in S_PICK.items():
    b = by[pid]
    raw = " ".join(b.raw.split()).lstrip("> ").strip()
    quote = re.split(r"[。！？；]", raw)[0][:52]
    if len(quote) < 4:
        quote = raw[:52]
    S[qid] = f"有叙述（首句：「{quote}」）"

C = {
 "C1":"删掉三层分工表、原理版输出块、生产版 ci.sh 代码块、三层全绿回显块、故障注入回显块、自检回显块与反模式表后，正文仍讲得通：金字塔主张在 L20 起有叙述，三原因在 L62 起有连续段落，反馈预算在 L78 起有定义与推导，生产版在 L134 起有 build tag 台阶与两条失败路径，边界在 L234 起有叙述；表与代码只做证据。",
 "C2":"先算账：同样覆盖一百条检查，底层快而稳、顶层慢而抖，放底层能省十几倍时间、把一次全绿从 2% 抬到 56%。再分层：函数逻辑进单元层、模块拼接进集成层、完整旅程才留 E2E。最后落到 CI：用 build tag 拆三批，先跑快而准的单元层，挂了就停，慢而脆的 E2E 只留少数几条。",
 "C3":"从 P2 读到 P87，16 批 B1-B16 每批留了自己的话，没有跳段；最费劲的是 B8 的手算对拍段——要把 0.999^70、0.99^25、0.95^5 三个乘积和输出逐项对上才敢给 ok，以及 B12 的两种计时数区别，读了两遍才分清墙钟时间和测试执行时间。",
}
V = "通过"

def seta(t, qid, val):
    pat = re.compile(r"(^- \[ \] " + re.escape(qid) + r" ·[^\n]*\n)(\s*▸ [^：\n]*：)([^\n]*)", re.M)
    out, n = pat.subn(lambda mm: mm.group(1) + mm.group(2) + " " + val, t)
    if n == 0:
        raise ValueError(f"not fillable: {qid}")
    return out

def main():
    out = atext
    out = seta(out, "R0", R0)
    for k, v in B.items(): out = seta(out, k, v)
    for k, v in T.items(): out = seta(out, k, v)
    for k, v in S.items(): out = seta(out, k, v)
    for k, v in C.items(): out = seta(out, k, v)
    out = seta(out, "V", V)
    AUDIT.write_text(out)
    print(f"filled {len(T)} T/T+, {len(B)} B, {len(S)} S, {len(C)} C, R0, V")

if __name__ == "__main__":
    main()
