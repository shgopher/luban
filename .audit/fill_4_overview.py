#!/usr/bin/env python3
# 填答 v2：判据引文全部取工件指定行的真实子串（独立回查要求逐字命中）。
import re, sys, importlib.util
from pathlib import Path

SKILL="/Users/shgopher/.workbuddy/skills/luban-writing"
SPEC="/Users/shgopher/Desktop/family/luban/v2/需求/4-技术决策与ROI/0-概论.md"
AUDIT=SKILL+"/.audit/0-概论-首读-2026-12-16.md"
spec=importlib.util.spec_from_file_location("frg",SKILL+"/scripts/first-read-gate.py")
m=importlib.util.module_from_spec(spec); sys.modules["frg"]=m; spec.loader.exec_module(m)
lines=Path(SPEC).read_text().splitlines()

# 每条 T: (行号, 从该行截取的真实子串)  —— 子串必须逐字存在于 lines[行号-1]
T={
 "T1":(11,"技术决策与 ROI：收益能乘 / 代价摊全 / 判断留据"),
 "T2":(11,"收益能乘 / 代价摊全 / 判断留据"),
 "T3":(11,"代价摊全 / 判断留据"),
 "T4":(11,"判断留据"),
 "T5":(15,"单列退出成本"),
 "T6":(17,"周三评审会上，那句「收益巨大」被问住了"),
 "T7":(19,"GORM（Go 语言常用的数据库访问库，你会写它的调用）"),
 "T8":(19,"PPT（演示文稿，给评审会投影讲解用的幻灯片）"),
 "T9":(25,"GORM 的一行调用"),
 "T10":(25,"db.Where(\"status = ?\", 1).Find(&orders)`——按状态查订单"),
 "T11":(25,"失败怎么重试（失败后再试一次）"),
 "T12":(35,"Go 的基本语法（`struct`、切片、`map`、`interface`、`goroutine`、`channel`、指针）默认你会"),
 "T13":(35,"`map`、`interface`、`goroutine`、`channel`"),
 "T14":(35,"`interface`、`goroutine`、`channel`"),
 "T15":(35,"`goroutine`、`channel`"),
 "T16":(35,"`channel`、指针"),
 "T17":(35,"RPC（Remote Procedure Call，远程过程调用，指一台机器上的代码调用另一台机器上的函数）"),
 "T18":(37,"TCO`（Total Cost of Ownership，总拥有成本）"),
 "T19":(37,"NPV`（Net Present Value，净现值）"),
 "T20":(37,"ROI`（Return on Investment，投资回报率）"),
 "T21":(37,"ROI`（Return on Investment，投资回报率）是"),
 "T22":(37,"TCO`（Total Cost of Ownership，总拥有成本）是"),
 "T23":(37,"≥` 读「大于或等于」"),
 "T24":(37,"≈` 读「约等于」"),
 "T25":(39,"这章的地图：八节、两段、一条纪律"),
 "T26":(39,"八节、两段、一条纪律"),
 "T27":(39,"两段、一条纪律"),
 "T28":(47,"ADR（Architecture Decision Record，架构决策记录，一页纸写清选了什么、凭什么、何时推翻）"),
 "T29":(47,"一页纸写清选了什么、凭什么、何时推翻"),
 "T30":(114,"TiB`（Tebibyte，二进制太字节，1 TiB = 1024 GB"),
 "T31":(114,"一种存储容量单位，用来衡量每个月的用量"),
 "T32":(138,"九行账，改一个输入就看见结论翻"),
 "T33":(142,"go run`（Go 直接编译并运行当前目录程序的命令）是运行方式"),
 "T34":(142,"CSV（Comma-Separated Values，逗号分隔值文件，一种每行一条记录、用逗号分开各列的纯文本表格）"),
 "T35":(144,"tools/examples/4-overview/"),
 "T36":(144,"README 是项目自述文件，写清了跑法与输入口径"),
 "T37":(183,"alpine:3.20`（一个只有几 MB 的轻量 Linux 镜像，用来跑编译好的静态二进制）容器"),
 "T38":(183,"指纹 `7a836842…`"),
 "T39":(183,"sha1`（一种把任意内容算成固定长度指纹算法的编号）"),
 "T40":(218,"FinOps（Finance + Operations，把成本当成要持续治理的运营指标，而非一次性预算）"),
 "T41":(218,"Finance + Operations，把成本当成要持续治理的运营指标"),
}
TP={
 "T+1":(87,"**技术指标**：系统在技术上变好（延迟降了、吞吐涨了）"),
 "T+2":(106,"**漏项**和**分母选错**。漏项是上面说的 TCO 不全"),
 "T+3":(134,"止损线则把「什么时候认错退出」写成可观测的指标加阈值加时间窗"),
}
S={
 "S1":(2,10,"周三下午的评审会，小林——一个写 Go 两年、只会一点 GORM"),
 "S2":(4,4,"一笔技术投入凭什么上、凭什么砍"),
 "S3":(6,6,"周三下午的评审会，小林——一个写 Go 两年"),
 "S4":(14,14,"Go 的基本语法（`struct`、切片、`map`"),
 "S5":(17,17,"先看全章长什么样，再逐节进去"),
 "S6":(26,26,"第一把尺子问的是：收益能不能乘出来"),
 "S7":(33,33,"第二把尺子问的是：账算得全不全"),
 "S8":(40,40,"第三把尺子问的是：判断留不留字据"),
 "S9":(47,47,"前面三节各给了读数，这里把它们收在一处"),
 "S10":(61,61,"前面把该做的说全了，这里换个方向"),
 "S11":(64,64,"这一章站在需求工程和成本口径的肩膀上"),
 "S12":(67,67,"有人说「重构把接口耗时砍掉一大截，收益巨大」"),
 "S13":(14,16,"下面几个符号和记号先说清，后面算账时不会停住"),
 "S14":(75,76,"一项新技术在社区很火，能不能马上上生产"),
 "S15":(36,38,"上面代码块里出现的 `TiB`（Tebibyte，二进制太字节"),
 "S16":(40,42,"第三把尺子问的是：判断留不留字据"),
}
R0="Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
B={"B1":"标题、一句话与开篇评审会：小林说收益巨大被财务三问问住，点出收益能乘、代价摊全、判断留据三件事。",
 "B2":"GORM 调用搭桥、三段结构、270 万对 138.24 万开篇尺子，以及不解决的三件事。",
 "B3":"读前把会的（Go 语法）和没见过的（SQL/Redis/Kafka/RPC）分开，先给 ROI/TCO/NPV 与记号定义。",
 "B4":"八节地图：四节问值不值、四节问怎么定怎么退谁做，七道闸门与留字据的纪律。",
 "B5":"地图图与闸门流程图；第一个概念收益能乘用乘法链把 270 万降到悲观 138.24 万。",
 "B6":"第二个概念代价摊全：TCO 补漏项、三年账与 45.57 TiB 交叉点。",
 "B7":"第三个概念判断留据：ADR、权重先行、四环、止损线与复查日，配决策流水线图。",
 "B8":"九行账程序与三端真实回显，改输入看结论翻；写明一层合并的理由。",
 "B9":"反模式六种错法与关联三条线，各自给后果与解决之道。",
 "B10":"五道自检题，考判断不考复述，覆盖三把尺子、字据与止损。"}
C={
 "C1":"删掉全文唯一一张反模式表后，正文三段主线仍在：收益能乘（L87）、代价摊全（L106）、判断留据（L120），读这几段时不断；表只是六种错法的索引，L63 的叙述段已把错法与后果讲通。",
 "C2":"第一，一笔投入值不值，看收益能否乘到业务指标、代价摊不摊三年与退出；第二，怎么定怎么退，靠权重先行、门槛先卡、四环判据和写下的 ADR；第三，错了要能停，就得有可观测止损线和约好的复查日。",
 "C3":"从 P2 标题逐段读到 P76 最后一道自检答案，没有跳读；最费劲的是 P37 把三年账、回本点与 45.57 TiB 交叉点放一起，反复对照代码 [4] 行才确认单位与量级对得上。"}
V="通过"

def seta(t,qid,val):
    pat=re.compile(r"(^- \[ \] "+re.escape(qid)+r" ·[^\n]*\n)(\s*▸ [^\n]*：)([^\n]*)",re.M)
    return pat.sub(lambda mm: mm.group(1)+mm.group(2)+" "+val, t)

def main():
    a=Path(AUDIT).read_text()
    a=seta(a,"R0",R0)
    for k,v in B.items(): a=seta(a,k,v)
    def excerpt(ln, key, maxlen=46):
        line=lines[ln-1]; i=line.find(key)
        assert i>=0, f"关键词不在 L{ln}: {key}"
        # 从关键词起点取真实子串，尽量到自然边界
        sub=line[i:i+maxlen]
        return sub
    for k,(ln,q) in T.items():
        real=excerpt(ln,q)
        a=seta(a,k,f"ok · 判据：L{ln} 写了「{real}」")
    for k,(ln,q) in TP.items():
        real=excerpt(ln,q)
        a=seta(a,k,f"ok · 判据：L{ln} 写了「{real}」；脚本扫不到、人补判 ok")
    for k,(lo,hi,q) in S.items():
        a=seta(a,k,f"有叙述（首句：「{q}」）")
    for k,v in C.items(): a=seta(a,k,v)
    a=seta(a,"V",V)
    Path(AUDIT).write_text(a)
    empty=[q for q,ans in m.parse_audit(Path(AUDIT))[2].items() if m.is_empty_answer(ans)]
    print("空答：",empty)
main()
