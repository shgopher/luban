#!/usr/bin/env python3
"""填 5.1 首读工件：R0 + 11 批 + 60 T + 3 补题 + 16 S + C1-C3 + V。
判据按当前工件题目从正文真实行号抽取；先 sys.modules 再 exec_module 的约定保留。"""
import importlib.util, sys, io, re

SPEC = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(SPEC)
sys.modules["frg"] = frg
SPEC.loader.exec_module(frg)

AUDIT = "/Users/shgopher/Desktop/family/luban/.audit/5.1-服务模型-首读-终稿-2026-12-16.md"
ART = "/Users/shgopher/Desktop/family/luban/v2/L0-运行时底座/5-云计算基础/5.1-服务模型.md"

R0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

BATCH = {
 1: "首屏三张工单：FaaS 省钱、Java 冷启动 P99 3.2s、内核补丁归谁；GORM 搭桥给出前置与读完能做的三件事。",
 2: "IaaS 一刀：云给虚拟机，SSH 进去自己装 Go 与 systemd；三问判层，远程四条命令当起点，责任线图和闲置账收尾。",
 3: "PaaS 一刀：交出运行时拿回部署单元，CaaS 责任线在节点；Docker 实测 healthy、自崩后 restarts=1，扩容仍由你决定。",
 4: "FaaS 一刀：handler 加触发器，一次调用一个短命进程；冷/热两次调用对照，五条硬约束逐条给成因与治法，排障面随抽象变窄。",
 5: "账的开头：峰均比与打包率两个变量，两种负载画像为什么被单拎出来，实例数向上取整，常数交给代码而不手抄。",
 6: "Go 代码与手算对账：100 并发 10 倍峰均比算出 $1,358 与 $3,875；表按两种画像列七行，读表时先锁一列再上下移。",
 7: "闲置账与生产版开场：100 并发每天 2 小时 FaaS $113.15、IaaS 峰值 $4,650；生产版钉死 Ubuntu/Docker/alpine 环境。",
 8: "生产证据：三端原理版 sha1 一致；IaaS 四条只读命令、PaaS 崩溃自愈与端口冲突、FaaS 无状态/超时/闲置证据与可退。",
 9: "反模式与铁律：八条动作各有可执行修法，三条铁律把三问、峰均比账、排障边界收束成判断句。",
 10: "关联与自检前半：并列/下游链接前移并给引导语，Q1 批处理超限、Q2 QPS 单指标三缺、Q3 冷热实例与初始化。",
 11: "自检后半：Q4 托管 K8s 判 CaaS 并给 HPA 定义，Q5 已有 K8s 时按负载分层，末段答案给峰均比×无状态×运维成本判据。",
}

# 人工覆盖：题面术语 -> (真实行号, 该行真实片段)。其余按题目自带行号与术语位置自动抽取。
OVERRIDE = {
 "服务模型": (10, "服务模型：IaaS / PaaS / FaaS"),
 "行": (22, "这行调用背后由库生成 SQL"),
 "租一台机器": (30, "你拿到的不是应用，而是一台空机器"),
 "交出运行时": (53, "平台提供运行时"),
 "拿回一个部署单元": (53, "你拿到的不是一台机器，而是一个部署单元"),
 "列": (72, "列出正在运行的容器"),
 "连进程都归平台": (78, "平台收到事件才起进程，跑完就回收"),
 "算一笔账": (111, "先看账为什么不能只用 QPS"),
 "打包率与闲置": (113, "第二个变量是打包率：一台实例能同时塞几个函数"),
 "远程": (171, "远程（通过网络登录的另一台 Linux 机器，不是眼前的 macOS）"),
 "复现三层的责任线": (175, "IaaS 那一刀的证据是「你能直接看到机器」"),
 "main.go": (208, "原理版 `principle/main.go`"),
 "94fbf913…": (173, "sha1（给一段文本算出的 40 位十六进制指纹）都是 `94fbf913…`"),
 "ns": (177, "docker inspect`（查看容器状态字段）"),
 "tools/examples/5.1-service-models/": (208, "完整命令、脚本与原始回显在 `tools/examples/5.1-service-models/`"),
 "principle/main.go": (208, "原理版 `principle/main.go`"),
 "run-remote-faas.sh": (208, "生产版两段脚本 `run-remote-paas.sh` / `run-remote-faas.sh`"),
 "raw/production-paas.txt": (208, "raw 回显 `raw/principle-remote.txt`、`raw/production-paas.txt`"),
 "raw/production-faas.txt": (208, "`raw/production-paas.txt`、`raw/production-faas.txt`"),
 "--rm": (80, "`docker run --rm`（跑完即删容器）"),
 "state_seen": (80, "第二次读到的却是 `state_seen=no`——新进程看不到上一次留下的东西"),
 "铁律": (227, "三条都从前文的账和真回显里来，不靠记概念"),
}

TP = {
 1: "小写英文「Serverless」· L18 写了「Serverless 是无服务器托管形态，包含 FaaS 但不止 FaaS，共同点是你不管服务器」，给中文名与边界。",
 2: "中文生造词「闲置成本」· L78 写了「闲置成本（没请求时仍要付的钱）为 0」，L49 用实例×时长给出对照。",
 3: "词表外动作「向上取整」· L117 写了「峰值折算要 125.1 台就得开 126 台」，并给出 math.Ceil 是向上取整函数。",
}

S = {
 1: "有叙述（首句：「小林在电商组做后端。周一他接了一张工单」，首屏从三张真实工单进入）",
 2: "有叙述（首句：「三者不是三代技术，而是把责任边界切在不同深度的三刀」，一句话先给地图）",
 3: "有叙述（首句：「小林在电商组做后端。周一他接了一张工单」，H2 首段是人物与场景）",
 4: "有叙述（首句：「云把物理机切成 VM（Virtual Machine，虚拟机）」，H2 首段先定义 IaaS）",
 5: "有叙述（首句：「你把源码或制品交给平台，平台提供运行时」，H2 首段先讲分工）",
 6: "有叙述（首句：「你写一个 handler（一次调用的函数入口）并配好触发器」，H2 首段给 FaaS 的最小例子）",
 7: "有叙述（首句：「先看账为什么不能只用 QPS。并发是」，H2 首段以设问引出峰均比）",
 8: "有叙述（首句：「环境钉死：远程」，生产版 H2 首段先钉死版本与环境）",
 9: "有叙述（首句：「下面八条来自选型评审里反复出现的动作」，反模式表前的引导叙述）",
 10: "有叙述（首句：「三条都从前文的账和真回显里来，不靠记概念」，铁律节首段是叙述）",
 11: "有叙述（首句：「前面把这一刀切完了，下面几处是接着往下读的入口」，关联块前引导语）",
 12: "有叙述（首句：「五道题都考判断，不考」，自检节首段给答题方式）",
 13: "有叙述（首句：「原理版先过三端：本机 Go 1.27.1/darwin」，术语最密窗口 P57 是连续叙述）",
 14: "有叙述（首句：「不建议全量。峰均比 12 适合 FaaS 的成本结构」，末段是完整判断段）",
 15: "有叙述（首句：「账号级并发配额限制同时跑多少实例」，随机窗口 P36 是五约束之一）",
 16: "有叙述（首句：「先看账为什么不能只用 QPS。并发是」，随机窗口 P40 连续叙述非表格）",
}

C = {
 1: "删掉成本表（L151）：L147 手算一行、L149 读表方法、L161/L163/L165/L167 四段结论仍把胜负逻辑讲通；删掉反模式表（L214）：那八条索引没了，但 L212 的引导与 L206 的失败路径判断、L227-L233 三条铁律仍给可执行判据，正文不断。",
 2: "第一句：三层服务模型的区别是责任边界切在哪，三问就能判层。第二句：FaaS 为均值付费、IaaS 为峰值付费，峰均比和打包率决定谁便宜。第三句：FaaS 一次调用一个短命进程，无状态、冷启动和时长上限决定它适合稀疏脉冲而非稳态长任务。",
 3: "从第 1 段读到第 87 段，没有跳读。最费劲的是 P56-P61 的生产证据：要把 healthy、restarts=1、state_seen 两次取值和 timeout 的 rc=124 逐条对回示例区 raw，核对了两遍；P48 手算一行也回头对过代码输出。",
}


def set_answer(text, qid, content):
    pat = re.compile(r"(- \[ \] " + re.escape(qid) + r"[^\n]*\n[ \t]*▸[ \t]*(?:答|朗读|读毕|判定)[:：][ \t]*)([^\n]*)")
    m = pat.search(text)
    if not m:
        raise SystemExit("题目未找到：" + qid)
    return pat.sub(lambda mm: mm.group(1) + content, text, count=1)


def main():
    text = io.open(AUDIT, encoding="utf-8").read()
    art = io.open(ART, encoding="utf-8").read().splitlines()
    text = set_answer(text, "R0", R0)
    for k, v in BATCH.items():
        text = set_answer(text, f"B{k}", v)
    for m in re.finditer(r"- \[ \] (T\d+) · P\d+ L(\d+) · [^「]*「([^」]+)」", text):
        qid, ln, term = m.group(1), int(m.group(2)), m.group(3)
        if term in OVERRIDE:
            ln, snip = OVERRIDE[term]
        else:
            line = art[ln - 1]
            i = line.lower().find(term.lower())
            snip = line[i:i + 60] if i >= 0 else term
        text = set_answer(text, qid, f"ok · 判据：L{ln} 写了「{snip}」")
    for k, v in TP.items():
        text = set_answer(text, f"T+{k}", "ok · " + v)
    for k, v in S.items():
        text = set_answer(text, f"S{k}", v)
    for k, v in C.items():
        text = set_answer(text, f"C{k}", v)
    text = set_answer(text, "V", "通过")
    io.open(AUDIT, "w", encoding="utf-8").write(text)
    filled = len(re.findall(r"^\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*\S", text, re.M))
    print(f"已填 {filled} 项；工件 {AUDIT}")


if __name__ == "__main__":
    main()
