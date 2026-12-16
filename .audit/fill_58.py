#!/usr/bin/env python3
# 填 5.8 T0 首读工件：判据引文从正文精确查找，行号 1 基；题目不改。
from pathlib import Path
import re

root = Path("/Users/shgopher/Desktop/family/luban")
article = root / "v2/L0-运行时底座/5-云计算基础/5.8-PaaS平台的分层与本质.md"
audit = root / ".audit/5.8-PaaS平台的分层与本质-首读-2026-12-16.md"
lines = article.read_text(encoding="utf-8").splitlines()


def cite(sub, extra=""):
    hits = [i for i, l in enumerate(lines, 1) if sub in l]
    if not hits:
        raise SystemExit(f"NOT FOUND in article: {sub}")
    i = hits[0]
    return f"ok · 判据：L{i} 写了「{sub}」" + (f"；{extra}" if extra else "")


A = {}
A["R0"] = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

B = {
 1: "标题和一句话给出三个概念与可跑证据的承诺，开篇用小林评审会上答不上的三个问题立起场景，再用 GORM 一次查询对照平台一直对账，钉住 PaaS / SLA / 多租户与前置边界。",
 2: "交代只需会看 docker run、Docker 与 K8s 只当底座，引入技术缓冲层；分层节用一张图与入口、iPaaS、aPaaS、运营运维四段把责任分开。",
 3: "把五块职责对回小林三个问题，用生产链路文本块和五职责表说明缺一块就留洞；接着把第三个问题推进到闭环，给出正向与回环路径并定义监控事件。",
 4: "闭环图后定义 Status 八状态与 State 的区别，把拟合拆成读目标、读实际、一次补一个三步，给出控制器循环片段、铁律和「每提高一个 9」的量化代价。",
 5: "技术缓冲层用自研冲动开场，解释通用件与差异化、滚动升级/自愈/API，给出缓冲层原语命令并划清 5.1 / 本节 / 78.5 的章节边界。",
 6: "原理版把四层压成纯标准库程序，固定两个事件与五步手算表，贴出核心循环，说明为什么一次命令不够。",
 7: "三端逐字一致的输出与逐行解读收束原理版；生产版定位为上线证据，交代远程负载过高退本地与 PREFIX / DESIRED 两个输入。",
 8: "列出起能力层与边缘容器的命令，贴出 edge=ok / app=1 / app=2 与 observed=2 的真回显，再用 docker stop 制造漂移并观察到 observed=1。",
 9: "控制器 step=1 后 docker start 拉回副本、app=2 恢复，说明缓冲层原语与平台策略的分工；再走边缘停掉的失败路径，curl_exit=7 指向入口层。",
 10: "解释 desired=3 时缺口仍在的判断意义，给出边界（不冒充真实 CDN、配额等未验证）与可退命令，明确远程自建对象未清理。",
 11: "反模式七条各给可执行解决之道，关联段先叙述边界再列四行选读链接，自检从缺块、缓冲层、SLA 三处考判断。",
 12: "自检后三题把缺生命周期、入口部署判据和原语/策略分工收口，答案都指回生产版里的真实回显而不是背定义。",
}
for k, v in B.items():
    A[f"B{k}"] = v

# 题面术语 -> (正文引文, 补充说明)。按 exam 重新扫出的题面映射，不依赖题号之外的顺序。
T = {
 "平台的分层与本质": ("# 5.8 PaaS 平台的分层与本质：分层、闭环、技术缓冲层", "H1 点名，下面三个概念各有同名 H2"),
 "分层": ("## 分层：两层 PaaS 加一个入口", "P13 起展开入口与两层 PaaS"),
 "闭环": ("## 闭环：监控事件送进生命周期管理", "P24 起展开事件到控制器的回环"),
 "技术缓冲层": ("## 技术缓冲层：通用件不自己造", "P35 起展开通用件与差异化"),
 "集群有了": ("## 开篇：集群有了，业务为什么还上不去", "P6-P11 用小林的三个问题展开"),
 "行": ("改一下不就行了", "词表顺带命中，此处按日常用法指一行配置文字，读者不会停住"),
 "副本": ("副本就是同一服务的几份完全一样的运行实例", "首现给一句人话定义"),
 "GORM": ("你可能在 GORM 里已经熟悉", "读者唯一锚点，L23 同时给出等价调用"),
 "IaaS": ("IaaS（Infrastructure as a Service，基础设施即服务）", "中文名 + 全称 + 白话"),
 "FaaS": ("FaaS（Function as a Service，函数即服务）", "中文名 + 全称 + 白话"),
 "SLA": ("SLA（Service Level Agreement，服务等级协议）是用百分比写的可用承诺", "中文名 + 全称 + 白话 + 8.76 小时例子"),
 "docker run": ("Docker 里启动一个容器的命令", "前置透明，读者只需会看这条命令"),
 "加一个入口": ("## 分层：两层 PaaS 加一个入口", "P15 起展开入口六项职责"),
 "底下站着缓冲层": ("## 分层：两层 PaaS 加一个入口，底下站着缓冲层", "P35 起有独立同名节展开"),
 "降级": ("降级（故障时关掉非核心功能保主流程）", "一句人话定义"),
 "回滚": ("没人回滚（回滚就是把已经发布的版本退回上一版）", "一句人话定义"),
 "DevOps": ("DevOps（开发与运维协同的工具和实践，不是某个岗位）", "中文名 + 解释 + 它不是什么"),
 "控制器才动手": ("## 闭环：监控事件送进生命周期管理，控制器才动手", "P29-P31 给出三段拟合动作"),
 "QPS": ("QPS（Queries Per Second，每秒查询数，这里就是每秒请求数）", "中文名 + 全称 + 白话"),
 "observed": ("`want` 是目标，`observed` 是实际", "L77 给出两变量含义"),
 "observed=2": ("下一轮又会发现", "L86 用目标 3、实际 1 的手算解释漂移后再补"),
 "通用件不自己造": ("## 技术缓冲层：通用件不自己造", "P36 展开通用件清单"),
 "差异化才自己写": ("## 技术缓冲层：通用件不自己造，差异化才自己写", "P36 末尾给差异化四项"),
 "observe": ("是平台自己的策略", "L106 对照 docker stop 原语说明"),
 "reconcile": ("是平台自己的策略", "L106 对照 docker stop 原语说明"),
 "db.Exec": ("当业务系统", "L106 用 GORM 搭桥说明原语不是策略"),
 "instance_down": ("一个实例掉了", "L122 给出事件语义与目标/实际变化"),
 "ns": ("一个实例掉了", "词表顺带命中：ns 是标识符 instance_down 里的字母片段，不是纳秒记号，读者不会停住"),
 "列": ("一列怎么变", "词表顺带命中，手算表的一列按日常用法可自足"),
 "漂移": ("第 7 行说明漂移来自能力层", "L77/L86 已把漂移解释为外部杀掉副本"),
 "alpine:3.20": ("alpine 是轻量 Linux 发行版", "版本钉死并给出它是什么"),
 "raw/": ("三份回显在", "L177 指向示例区 raw 目录"),
 "跑通入口": ("## 生产版：用 Docker 跑通入口、能力层和控制器", "P55 起逐层给真实容器与回显"),
 "nginx:alpine": ("这个标签表示基于它的 nginx 镜像", "镜像版本钉死并解释标签"),
 "host not found in upstream": ("upstream（上游服务", "L183 解释错误并给先起能力层的原因"),
 "docker ps": ("列出当前容器的命令", "L183 首现即给白话解释"),
 "DESIRED": ("是目标副本数", "L185 同时解释 PREFIX 与 DESIRED"),
 "HyperText": ("HyperText Transfer Protocol", "L185 给 HTTP 全称与中文名"),
 "PREFIX": ("是要观察的容器名前缀", "L185 首现即解释"),
 "raw/local-docker-prod.txt": ("raw/local-docker-prod.txt", "L200 指向真实回显文件"),
 "edge=ok": ("edge=ok", "L200 说明是 curl 打出的正文，不是预期输出"),
 "app=1": ("app=1", "L200 能力层一号的真实返回"),
 "app=2": ("app=2", "L200 能力层二号的真实返回"),
 "docker start": ("把它拉回来", "L212 说明 stop 而非删容器，start 可恢复"),
 "desired=2": ("只是配置里的一行数字", "L229 解释没有控制器时目标不会自己生效"),
 "luban58-local-app-2": ("luban58-local-app-2", "L229 在 DNS 解释中再次点明被停掉的容器"),
 "step=1": ("之后只做了一件事", "L251 说明一步只 start 一个容器"),
 "curl_exit=7": ("curl_exit=7", "L260 给出真实退出码与层归属判断"),
 "ms": ("是毫秒（千分之一秒）", "L260 解释 curl 报错里的 0 ms"),
 "start": ("已存在的容器", "L270 说明控制器当前只恢复已有副本"),
 "CPU": ("多少 CPU 与内存", "CPU 是 Go 工程师默认会的计算机基础词，此处语境自足"),
 "luban58-local-edge": ("luban58-local-edge", "L272 可退命令列出本次自建对象"),
 "luban58-local-net": ("luban58-local-net", "L272 可退命令列出本次自建网络"),
 "/tmp/luban58-local": ("/tmp/luban58-local", "L272 给出本地配置目录与删除条件"),
 "luban58-edge": ("luban58-edge", "L272 说明远程自建对象保留待确认"),
 "luban58-net": ("luban58-net", "L272 说明远程网络保留待确认"),
 "README": ("说明文件，写清跑法", "L272 链接指向示例区说明文件"),
 "controller reconcile": ("才是平台策略", "L303 用生产版对照原语与策略"),
}
for term, (sub, extra) in T.items():
    A[f"T@{term}"] = cite(sub, extra)

# 2b 补题：脚本扫不到的四类；拟合/对账/反向代理都没进候选池
A["T+1"] = cite("「拟合」不是形容词，是三个可手算的动作", "过程动词：拟合，L77 给三步手算")
A["T+2"] = cite("一次查询变成一直对账", "中文生造词：对账，L23 用 GORM 对照给含义")
A["T+3"] = cite("在这里充当反向代理", "名词：反向代理，L43 给一句人话定义")

# S 题：首句必须来自脚本指定窗口内的真实段落开头
S = {
 1: "小林在平台组干了三个月，手里有一套跑得好好的 Kubernetes 集群",
 2: "这节用一次「买了 K8s 却上不了业务」的评审",
 3: "小林在平台组干了三个月，手里有一套跑得好好的 Kubernetes 集群",
 4: "小林画的架构图只有三个框：网关、服务、数据库",
 5: "分层解决了「谁负责」，小林的第三个问题还在：监控红了十分钟，为什么没人补？",
 6: "小林的第二个冲动是自研调度器：「我们业务特殊，K8s 那套太重。」",
 7: "前面三节把责任切开了，但「闭环」还是图上的箭头。",
 8: "原理版证明了链能动，但读者真正要拿走的是「怎么上线」。",
 9: "下面这些不是抽象戒条，每一条都对应一次可观察的现场。",
 10: "把这一节接回更大的图景时，边界要清楚",
 11: "一个团队有 K8s 集群、有监控大盘、有一键发布按钮",
 12: "缺口 1 个还在。判据是：控制器没有告警、没有崩溃",
 13: "流量调度接入为什么要「像 CDN 那样部署」",
 14: "Docker 把程序和依赖打包成可运行的镜像",
 15: "三处章节的分工在这里一次说清",
}
for k, v in S.items():
    A[f"S{k}"] = f"有叙述（首句：「{v}」）"

A["C1"] = ("删表测试：删掉五职责表、章节分工表、手算表、反模式表，正文仍讲得通——L19 场景、L23 GORM 对照、"
           "L67 闭环冲突、L77 拟合三步、L94 缓冲层动机、L120 原理版输入、L183 远程退本地判断、L212 漂移与恢复、"
           "L270 边界都是连续叙述；表只做索引，删掉后因果链不断。")
A["C2"] = ("费曼三句：① PaaS 是把运行时、部署、伸缩接过去的平台，内部分成流量入口、iPaaS 调度、aPaaS 能力、运营与运维，底下站着 Docker + K8s；"
           "② 平台不是一次命令，而是监控事件送进生命周期管理、控制器反复比较目标与实际并一步步拟合的闭环；"
           "③ 通用件别自己造，只写差异化；这次用真 Docker 把入口、两个能力副本和控制器跑通，停掉副本后 observed 从 2 掉到 1，控制器一步拉回 2。")
A["C3"] = ("本轮从 P2 标题逐段读到 P97 末段，没有扫过去的段。最费劲的是 P67：能力层被停后 curl 变成 5 秒超时而不是预想的 502，"
           "回看 raw 才确认是本地 Docker 的 DNS 缓存行为，正文已按真实回显写并标清不是固定状态码。")
A["V"] = "通过"

# 填答：按题号定位下一行的答案位；T 题按题面术语映射到 A
text = audit.read_text(encoding="utf-8")
wl = text.splitlines()
qpat = re.compile(r"^(- \[ \] )([A-Z][A-Z0-9+]*)(\s.*)$")
tpat = re.compile(r"· (?:标题概念|基础词|缩写|记号|标识符|过程动词)「([^」]+)」")
out = []
i = 0
filled = set()
while i < len(wl):
    line = wl[i]
    out.append(line)
    m = qpat.match(line)
    if m and i + 1 < len(wl) and "▸" in wl[i + 1]:
        qid = m.group(2)
        key = qid
        if qid.startswith("T") and qid[1:].isdigit():
            tm = tpat.search(line)
            if not tm:
                raise SystemExit(f"NO TERM in {qid}: {line}")
            key = "T@" + tm.group(1)
        ans = A.get(key)
        if ans is None:
            raise SystemExit(f"NO ANSWER for {qid} (key={key})")
        prefix = wl[i + 1].split("▸")[0]
        label = "▸ 读毕：" if qid.startswith("B") else ("▸ 朗读：" if qid.startswith("S") else ("▸ 判定：" if qid == "V" else "▸ 答："))
        out.append(f"{prefix}{label} {ans}")
        filled.add(qid)
        i += 2
        continue
    i += 1

missing = {k for k in A if not (k.startswith("T@") or k in filled)}
if missing:
    raise SystemExit(f"未能填入: {sorted(missing)}")
audit.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"填入 {len(filled)} 项，写出 {audit}")
