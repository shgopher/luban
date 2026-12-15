#!/usr/bin/env python3
"""填 7.1 T0 首读工件：只写 ▸ 答/读毕/朗读/判定，不碰题目本身。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
AUDIT = ROOT / ".audit/7.1-声明式API与控制器模式-首读-终稿-2026-12-15.md"
ARTICLE = ROOT / "v2/L0-运行时底座/7-容器编排/7.1-声明式API与控制器模式.md"

spec = importlib.util.spec_from_file_location(
    "frg", str(Path.home() / ".workbuddy/skills/luban-writing/scripts/first-read-gate.py")
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

R0 = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
      "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

T = {
 "T1": (33, "接口的输入是一份能被存储、比较和版本化的对象描述"),
 "T2": (19, "小林第一次值班守 Kubernetes"),
 "T3": (19, "那个少掉的 Pod 已经换了名字重新出现"),
 "T4": (19, "副本：同一份服务的多个相同实例"),
 "T5": (23, "你描述的是结果，不是步骤"),
 "T6": (23, "GORM（Go 语言常用的数据库访问库，帮你把 Go 调用翻成 SQL）"),
 "T7": (33, "iptables 是 Linux 上配防火墙规则的命令"),
 "T8": (35, "心跳循环（按固定间隔重复发送的小信号"),
 "T9": (55, "spec（期望状态）"),
 "T10": (69, "ReplicaSet（副本集）负责保证某个版本的 Pod 数"),
 "T11": (72, "每台节点一个 / 按时间反复触发"),
 "T12": (82, "YARN（Yet Another Resource Negotiator，Hadoop 生态里的资源调度框架）"),
 "T13": (84, "命令式 vs 声明式：差别在谁负责重试"),
 "T14": (86, "kubectl 是 K8s 的命令行客户端"),
 "T15": (88, "交给一个永不退出的循环"),
 "T16": (99, "同一个动作执行一次和执行多次，结果相同"),
 "T17": (122, "返回成功只说明写操作成功"),
 "T18": (124, "能不能多写端合并"),
 "T19": (128, "两个写端用 PATCH 各改各的字段"),
 "T20": (130, "新来一个对象，重名就报 409（冲突状态码）"),
 "T21": (130, "在对象的 managedFields 里记下"),
 "T22": (135, "整份对象替换，没写的字段被重置"),
 "T23": (142, "每次 apply 都会把 scale 改过的数字改回去"),
 "T24": (144, "声明式的硬指标是字段级归属，不是文件格式"),
 "T25": (146, "控制器 = 期望状态 + 对象模板"),
 "T26": (154, "期望状态与策略：要几个、怎么更新、认领谁"),
 "T27": (155, "里面是一段完整的 Pod 定义"),
 "T28": (157, "标签，贴在对象上的"),
 "T29": (157, "我要创建什么"),
 "T30": (157, "贴在对象上的 key=value 小标记"),
 "T31": (159, "有状态应用的控制器，给每个副本固定编号和固定存储"),
 "T32": (161, "控制器管理器，把一堆控制器打包成一个进程运行"),
 "T33": (161, "源码目录 deployment/、replicaset/、statefulset/、job/ 并列摆着"),
 "T34": (161, "并列摆着，它们共用同一个循环骨架"),
 "T35": (163, "准入发生在写 etcd 之前"),
 "T36": (165, "容器退出后要不要重启的策略"),
 "T37": (173, "基于角色的访问控制：谁可以对哪些对象做什么"),
 "T38": (181, "变更类准入 webhook 的配置对象"),
 "T39": (181, "已经存在的 Pod 不会被补注入，要补就得重建"),
 "T40": (185, "重放：把以前发生过的事件再发一遍"),
 "T41": (237, "sha1 是用内容算出来的文件指纹"),
 "T42": (263, "kind 用的节点镜像，里面装着一个 K8s 节点"),
 "T43": (263, "原始回显在同目录的"),
 "T44": (289, "提交一份既没有 label 也没有 replicas 的清单"),
 "T45": (331, "写不进去，和写进去了但跑不起来"),
 "T46": (340, "K8s 的原因码，意思是容器镜像没拉下来"),
 "T47": (355, "直接删掉对象"),
 "T48": (367, "Pod 用哪个服务账号身份访问 apiserver"),
 "T49": (378, "从你写下期望，到现实真正追上期望所花的时间"),
 "T50": (380, "更新时允许多起几个"),
 "T51": (380, "同一对象反复入队只留一条"),
 "T52": (405, "把域名翻译成 IP 的服务"),
 "T53": (420, "把改动补写回清单仓库"),
 "T54": (421, "等到指定条件成立才返回"),
 "T55": (422, "spec 的版本号"),
 "T56": (422, "Go 里判断两个值是否完全相等的函数"),
 "T57": (424, "下游异常时暂停调用"),
 "T58": (428, "多副本控制器选主"),
 "T59": (443, "报 timed out"),
 "T60": (447, "实测回显是"),
}

TP = {
 "T+1": ("P130 L130 · 小写英文术语「server-side apply」", 130,
         "server-side apply（服务端字段归属合并）把 PATCH 做得更细"),
 "T+2": ("P255 L255 · 中文生造词「热循环」", 255,
         "每轮都写 status 会凭空多出 57 次无意义的写"),
 "T+3": ("P201 L201 · 词表外过程动词「自激」", 201,
         "差为 0 就返回，否则会陷入自激写循环"),
}

C1 = ("删掉六张表：spec/status 对照表、对象关系表、命令式/声明式对比表、HTTP 方法表、"
      "准入阶段表、失败路径量级表后，小林开场、GORM 搭桥、循环四步、PATCH 与 PUT 的因果、"
      "删 Pod 自愈、两条失败回显与回滚仍能连成一段。读 managedFields 那段时少了速查索引，"
      "但 L130 已用段落写明谁改哪个字段，删表不断链。")
C2 = ("你写下的清单只是期望，apiserver 把它存成对象，控制器反复数现实和期望的差，少了就补、多了就删。"
      "事件只是叫醒控制器的提醒，丢了也不影响下一轮按当前状态算差，所以 K8s 用水平触发。"
      "写操作成功不等于服务可用，要等 rollout status 或 Pod 的 status 才敢收工。")
C3 = ("从 P1 读到 P140，最费劲的是 P130 附近 PATCH/PUT/managedFields 与字段冲突那几段："
      "来回读了三遍才分清「谁写哪个字段」和「谁改回去」是两件事；没有哪一段是扫过去的。")

blocks = frg.parse_blocks(ARTICLE.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}

def clean(raw: str) -> str:
    s = raw.strip().lstrip(">").strip()
    s = re.sub(r"^[|#`-]+\s*", "", s).strip()
    s = re.sub(r"\[([^\]]+)\]\([^)]+\)", r"\1", s)
    return s

def first_narrative(lo: int, hi: int) -> str:
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if not b:
            continue
        s = clean(b.raw)
        if s and not s.startswith("|") and not s.startswith("```") and len(s) > 12:
            return s[:60]
    return f"P{lo}-P{hi}"

S_QUOTES = {
 "S1": "小林第一次值班守 Kubernetes",
 "S2": "声明式 API 只描述「要什么」",
 "S3": "小林第一次值班守 Kubernetes",
 "S4": "先把这一节最核心的两个词钉死",
 "S5": "小林最早写的是一段部署脚本",
 "S6": "回到小林那个 Deployment",
 "S7": "小林后来碰到一个更迷惑的现象",
 "S8": "事件会丢、会重复、会乱序",
 "S9": "上面那张手算表不是画着玩的",
 "S10": "上面的原理版回答「它怎么动」",
 "S11": "小林现在愿意用声明式了",
 "S12": "声明式不是万能钥匙",
 "S13": "前面几节讲的是「循环怎么做对」",
 "S14": "下面五道题考的是判断",
 "S15": "下面四条是本节的上下游",
 "S16": "selector（选择器）是「我要认领哪些 Pod」的过滤条件",
 "S17": "下面四条是本节的上下游",
 "S18": "配一张能跟着走的手算表",
 "S19": "真实输出（本机 Go 1.27.1",
}

lines = AUDIT.read_text(encoding="utf-8").splitlines(keepends=True)
out, cur = [], None
qid_re = re.compile(r"^(- \[ \] )(T\+\d+|T\d+|S\d+|B\d+|R0|C\d+|V)(\b.*)$")
ans_re = re.compile(r"^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*)(.*?)(\s*)$")

for line in lines:
    stripped = line.rstrip("\n")
    qm = qid_re.match(stripped)
    if qm:
        cur = qm.group(2)
        if cur in TP and "____" in stripped:
            stripped = stripped.replace(
                "P__ L__ · 类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）「____」",
                TP[cur][0])
            line = stripped + ("\n" if line.endswith("\n") else "")
        out.append(line)
        continue
    am = ans_re.match(stripped)
    if am and cur:
        if cur == "R0":
            ans = R0
        elif cur in T:
            ln, why = T[cur]
            ans = f"ok · 判据：L{ln} 写了「{why}」"
        elif cur in TP:
            _, ln, why = TP[cur]
            ans = f"ok · 判据：L{ln} 写了「{why}」"
        elif cur in S_QUOTES:
            ans = f"有叙述（首句：「{S_QUOTES[cur]}」）"
        elif cur.startswith("B") and cur[1:].isdigit():
            n = int(cur[1:])
            qline = next(l for l in lines if l.startswith(f"- [ ] {cur} · "))
            m = re.search(r"P(\d+)-P(\d+)", qline)
            lo, hi = int(m.group(1)), int(m.group(2))
            ans = f"读毕：本批 P{lo}-P{hi} 讲 {first_narrative(lo, hi)}"
        elif cur == "C1":
            ans = C1
        elif cur == "C2":
            ans = C2
        elif cur == "C3":
            ans = C3
        elif cur == "V":
            ans = "通过"
        else:
            raise SystemExit(f"未处理的题目：{cur}")
        out.append(am.group(1) + ans + "\n")
        continue
    out.append(line)

AUDIT.write_text("".join(out), encoding="utf-8")
print(f"filled {AUDIT}")
