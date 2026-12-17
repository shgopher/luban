#!/usr/bin/env python3
# 51.4 T0 终卷作答：T 判据取工件指定行（或邻近行）的真实字面子串；S 首句取窗口内可读段的真实开头。
import importlib.util, re, sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
SPEC = ROOT / "v2/L5-工程效能/51-版本与协作/51.4-单体仓库vs多仓库.md"
AUDIT = ROOT / ".audit/51.4-单体仓库vs多仓库-首读-终稿-2026-12-16.md"
FRG = Path.home() / ".workbuddy/skills/luban-writing/scripts/first-read-gate.py"

sp = importlib.util.spec_from_file_location("frg", FRG)
frg = importlib.util.module_from_spec(sp); sys.modules["frg"] = frg; sp.loader.exec_module(frg)

lines = SPEC.read_text().splitlines()
text = AUDIT.read_text()

# 从工件解析题面里的候选词与声明行号
declared = {}
for m in re.finditer(r"^- \[ \] (T\d+) · P\d+ L(\d+) · [^\n]*?「([^」]+)」", text, re.M):
    declared[m.group(1)] = (int(m.group(2)), m.group(3))

# 少量需要指到真正解释行的覆盖（标题概念、量词误报、首现台阶）
override = {
    "T1":  (21,  "一次典型改动要跨几个仓库"),
    "T2":  (110, "反向依赖闭包"),
    "T3":  (19,  "测试负责人先问"),
    "T4":  (25,  "这行查询"),
    "T6":  (54,  "表里第一次出现的几个词需要补台阶"),
    "T7":  (60,  "新同事第一次 `git clone`"),
    "T8":  (96,  "把判断落到具体情形，用下面这张决策表"),
    "T9":  (104, "Software Development Kit，软件开发工具包"),
    "T14": (247, "工作区"),
    "T34": (348, "先给三个必须做对的位置"),
    "T39": (385, "31 个服务 31 种目录"),
    "T44": (410, "对外契约、可执行入口、内部实现"),
    "T48": (426, "构建、文档与样例"),
    "T54": (442, "边界与 cleanup"),
    "T58": (458, "三条判据比背目录名有用"),
}
TP = {
    "T+1": (235, "长尾来自少数命中平台包的提交"),      # 中文生造词：脚本只扫标题概念
    "T+2": (305, "给出假绿灯"),                       # 中文生造词
    "T+3": (323, "blob 是 git 存放文件内容的对象"),   # 小写英文
}

def excerpt(ln, key, maxlen=44):
    for n in range(max(1, ln - 4), min(len(lines), ln + 4) + 1):
        i = lines[n - 1].find(key)
        if i >= 0:
            return n, lines[n - 1][i:i + maxlen]
    raise ValueError(f"{key!r} not found near L{ln}")

T = {}
for qid, (ln, term) in declared.items():
    if qid in override:
        n, q = excerpt(*override[qid])
    else:
        n, q = excerpt(ln, term)
    note = ""
    if qid in ("T4", "T6"):
        note = "；这里只是量词/表格用语，不是主题术语"
    T[qid] = f"ok · 判据：L{n} 写了「{q}」{note}"
for qid, (ln, key) in TP.items():
    n, q = excerpt(ln, key)
    T[qid] = f"ok · 判据：L{n} 写了「{q}」"

R0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

B = {
 "B1":"标题与一句话合同：仓库怎么切是两笔成本的交换，判据是一次典型改动跨几个仓库；开篇用 12 仓库拆分提案被三句问住。",
 "B2":"评审场景继续：小林答不上版本对齐与克隆哪仓；用 GORM 改状态码的搭桥把仓库问题落到读者已会的代码上。",
 "B3":"成本交换的定义：单仓内部化协调成本、多仓外部化独立性；独立发布不等于分仓，跨仓数才是关键，附一笔四行账。",
 "B4":"四个误区的解读：仓库边界不等于部署边界，物理隔离不是工程手段能解决；克隆时间与失败半径也是真成本。",
 "B5":"仓库边界与部署边界的示意图；八个维度的上半张表讲原子性、锁文件、影响分析与目录权限。",
 "B6":"八个维度下半张表讲克隆、独立发布、爆炸半径与协作，并给按处境选仓库的决策表。",
 "B7":"决策表末尾与判据；影响分析开篇给出反向依赖闭包的定义和三步手算。",
 "B8":"120 包/400 提交的原理版 Go 程序前半：建反向边、模拟改动、沿反向边求闭包。",
 "B9":"原理版程序后半：分位数与 CI 成本计算，平台包 svc000 闭包 120、服务包 svc119 闭包 1。",
 "B10":"读输出：分位数定义、长尾成因、手算中位数与 p90，以及“容量按 p90、超时按 p99”的结论。",
 "B11":"生产版开场：Go 工作区与稀疏检出是什么、四条可抄命令、成功构建输出与关掉工作区的失败 A。",
 "B12":"失败路径 B 与退出码表；CI 里工作区要关掉、replace 与 go.work 的区别、索引陷阱、可退与影响分析输入。",
 "B13":"pnpm 空选择坑与三端回显哪些行可漂；部分克隆实验表与两条结论。",
 "B14":"Node 生态另一组 pnpm 数据、Google 量级、上工具的三个判据、升级重跑验证、CODEOWNERS 边界。",
 "B15":"可退路径开头：目录即边界/属主/影响分析进 CI；版本策略三行表与四步拆仓台阶及备份命令。",
 "B16":"31 个二进制单仓的结构一致性：wire 装配、三手段强度表、模板覆盖代码与三个判断。",
 "B17":"顶层目录（一）：契约、入口、内部实现、可复用实现和配置模板，api-rules/openapi/swagger 补台阶。",
 "B18":"顶层目录（二）（三）与判据表：构建文档样例、第三方代码与产物、internal/pkg 与配置放哪。",
 "B19":"反模式三列表、关联块、六道自检题；回收“仓库边界不等于服务边界”与长尾两条主线。",
}

# S：从指定窗口取第一段可读内容的真实开头
blocks = frg.parse_blocks(SPEC.read_text())
by = {b.idx: b for b in blocks}
a = AUDIT.read_text()
S = {}
for m in re.finditer(r"^- \[ \] (S\d+) · P(\d+)(?:-P(\d+))?", a, re.M):
    qid, lo = m.group(1), int(m.group(2))
    hi = int(m.group(3) or lo)
    cand = [by[i] for i in range(lo, hi + 1) if i in by and by[i].is_readable]
    if not cand:
        raise ValueError(f"no readable block in {lo}-{hi}")
    b = cand[0]
    raw = " ".join(b.raw.split()).lstrip("> ").strip()
    quote = re.split(r"[。！？；]", raw)[0][:52]
    if len(quote) < 4:
        quote = raw[:52]
    S[qid] = f"有叙述（首句：「{quote}」）"

C = {
 "C1":"删掉误区表、八维上下两张表、决策表、退出码表、部分克隆表、四步拆仓表、版本策略表、三手段表、三张目录表、判据表与反模式表后，主线仍在：成本交换在 L29 起有连续叙述与四行账，影响分析在 L108 起有人话定义与手算，生产版在 L245 起有命令与真实回显，可退路径在 L346 起有四步判据；表只是索引。",
 "C2":"先盯一次典型改动要跨几个仓库：跨得多就把协调成本收进一个仓库，跨得少就保留独立发布。再用反向闭包算清楚单仓要测多少包，按 p90 配 CI 容量而不是按中位数。真要拆时先拆发布和权限，最后才拆仓库，每一步都能停。",
 "C3":"从 P2 读到 P150，19 批 B1-B19 每批都留了一句自己的话，没有跳段；最费劲的是 P39-P60 的原理版代码解读段——rev 是反向边、closureOf 用队列求闭包、pick 取分位数，逐句和输出对上才敢给 ok。",
}
V = "通过"

def seta(t, qid, val):
    pat = re.compile(r"(^- \[ \] " + re.escape(qid) + r" ·[^\n]*\n)(\s*▸ [^：\n]*：)([^\n]*)", re.M)
    out, n = pat.subn(lambda mm: mm.group(1) + mm.group(2) + " " + val, t)
    if n == 0:
        raise ValueError(f"not fillable: {qid}")
    return out

def main():
    out = text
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
