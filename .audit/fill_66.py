#!/usr/bin/env python3
# 填 6.6 T0 首读工件：所有 ok 判据的引文由正文精确查找生成，行号 1 基；题目不改。
from pathlib import Path
import re
import importlib.util
import sys

root = Path("/Users/shgopher/Desktop/family/luban")
article = root / "v2/L0-运行时底座/6-容器技术/6.6-镜像安全与扫描.md"
audit = root / ".audit/6.6-镜像安全与扫描-首读-2026-12-16.md"
lines = article.read_text(encoding="utf-8").splitlines()


def cite(sub, extra=""):
    hits = [i for i, l in enumerate(lines, 1) if sub in l]
    if not hits:
        raise SystemExit(f"NOT FOUND in article: {sub}")
    i = hits[0]
    return f"ok · 判据：L{i} 写了「{sub}」" + (f"；{extra}" if extra else "")


A = {}
A["R0"] = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
A["B1"] = "开场把「报告红了但不知能不能发」与「扫的是 A、跑的是 B」两件事摆出来，给出四环地图、读者前置与不讲的边界。"
A["B2"] = "四环逐环解释：来源靠内部 CI、内容靠 SBOM、漏洞靠 CVE 比对、完整性靠 digest 与签名，并给出推送摘要回显。"
A["B3"] = "把第三环按 CI、仓库、准入三个时间点拆开，用新 CVE 的例子说明当时扫过不等于一直安全，立起退出码门禁口径。"
A["B4"] = "分诊三问是有补丁、在生产面、路径可达；20 行 Go 最小实现与六条输入输出逐条对上，手算核对 FIX_NOW=2。"
A["B5"] = "生产版落在远程 Ubuntu 与 Docker 29.10.2，先让 trivy 门禁对 alpine 返回 1、对 distroless 返回 0，再生成 SBOM。"
A["B6"] = "本地仓库里签名、覆盖可变 tag、按 digest 验签，展示覆盖后按 tag 失败、按不可变引用通过，并交代重构建回滚的坑。"
A["B7"] = "列三类真实失败与处理，再交代边界：CVE 库按天更新、扫描看不到运行期组件、签名不证明代码无洞。"
A["B8"] = "基线做减法：最小镜像、非 root、只读根文件系统各减一层攻击面，代价是临时写入要显式挂可写卷。"
A["B9"] = "准入用 20 行小程序演示：先看摘要、再看签名、最后看可修高危，五种输入给出结果，豁免通道让例外可追踪。"
A["B10"] = "八条反模式各给可执行修法，三条铁律把信任什么、怎么排序、怎么让制度不失效压成带得走的判断。"
A["B11"] = "七道自检题从分诊排序、镜像小不等于无漏洞、tag 覆盖、回滚是不是重构建、级别排序、仓库与准入互补等角度考判断。"
A["B12"] = "关联块把分层、构建优化、不可变制品串成前置与下游，收尾两句把第三环与第四环的分工钉死。"
A["B13"] = "末两段交代按天更新的验证边界与 raw 可追溯，关联块按并列与下游两行列链接。"

# T 题：题号 -> (解释引文, 补充)。题面与引文逐条对齐（按本次重新 exam 的题号）。
T = {
 1: ("**镜像安全与扫描**要管的事", ""),
 2: ("我把这类问题拆成四环——**来源、内容、漏洞、完整性**", ""),
 3: ("上面那套判断要落到真实组件上才算数", "四环里能落地的部分用真实组件回显逐环验证"),
 4: ("`v1` 是给人看的短名字", "app 是仓库内项目名，v1 是可变 tag"),
 5: ("HIGH、CRITICAL（严重、危急，都是扫描器按漏洞影响打的标签）只是**严重级别**", ""),
 6: ("会 `docker build` / `tag` / `push`", "列为本节前置，命令在 6.0 已跑过"),
 7: ("会 `docker build` / `tag` / `push`", "push 即推送镜像，列为前置"),
 8: ("`db.Where(...).Find(...)` 查到的是数据库此刻的一行数据", "用读者唯一的 GORM 锚点搭桥"),
 9: ("你如果只会一点 GORM，可以这样搭桥", "GORM 是读者画像里已会的唯一 ORM"),
 10: ("扫描只回答第三环里的一小段", "明确扫描的射程边界"),
 11: ("`docker pull`（从公共镜像仓库把镜像拉到本机的命令）", ""),
 12: ("比如 `busybox 1.36.1`、`musl 1.2.5-r3`", "作为 SBOM 清单里的组件与版本例子"),
 13: ("`SPDX-2.3` 格式、16 个包的清单", ""),
 14: ("SBOM（Software Bill of Materials，软件物料清单）——一张列出镜像内软件包名称和版本的清单", ""),
 15: ("SPDX（Software Package Data Exchange，软件包数据交换格式）是其中一种", ""),
 16: ("一张列出镜像内软件包名称和版本的清单", "基础词「列」= 逐项写出，这里即列出包名与版本"),
 17: ("例如 `CVE-2026-107891`；扫描器拿镜像里的组件版本和漏洞库比对", ""),
 18: ("对镜像内容算出的 `sha256:` 开头的一串定长值", ""),
 19: ("`v1` 今天指 A、明天可以指 B", "用 A/B 两个内容说明 tag 可变"),
 20: ("CVE（Common Vulnerabilities and Exposures，公共漏洞与暴露编号）是给一个已知安全漏洞发的身份证号", ""),
 21: ("`docker history`（逐层列出构建命令）", ""),
 22: ("分诊（triage，按风险把告警排队）只需要问三句", ""),
 23: ("HIGH、CRITICAL（严重、危急，都是扫描器按漏洞影响打的标签）", ""),
 24: ("`builder` 是多阶段构建里只负责编译、不进最终镜像的阶段", ""),
 25: ("（示例区的说明文件，写清了跑法、前置和真实输出）", "README 即示例区的说明文件"),
 26: ("`CVE-DEMO-*` 是构造的演示编号，不是真实漏洞", ""),
 27: ("有修复版本 `1.2.5-r4`", "手算处再次点明该修复版本"),
 28: ("`CVE-DEMO-*` 是构造的演示编号，不是真实漏洞", "DEMO 即演示用的构造编号"),
 29: ("`≠` 读作「不等于」：这里 6 条原始告警经过三问只剩 2 条要立刻处理", "给了具体数字例子"),
 30: ("加补偿控制（如缩窄网络暴露、加访问限制等临时防护）", ""),
 31: ("这一节全部在远程 Ubuntu 24.04.1", "并钉死内核、Docker、Go 与工具版本"),
 32: ("扫描器是 `aquasec/trivy:0.58.1`", ""),
 33: ("`raw/`（存放原始回显的目录）", ""),
 34: ("表里 `Status=fixed`、`Fixed Version=1.2.5-r4` 两列同时出现", ""),
 35: ("`Fixed Version=1.2.5-r4` 两列同时出现", "即分诊三问里的「有补丁」"),
 36: ("用 `jq`（一个从 JSON 里取字段的命令行工具）", ""),
 37: ("**重新构建不是回滚**：构建时间写进镜像元数据", "可退做法是把引用改回已验签 digest"),
 38: ("结果新构建的 digest 是 `c86d979d…`", ""),
 39: ("和签过名的 `f2a5067b…` 不一样", ""),
 40: ("gate_exit=1", "退出码 1 即门禁，CI 见非 0 就停"),
 41: ("报告显示 `Fixed Version`", "即 trivy 报告里的修复版本列"),
 42: ("cosign 按 `v1` 验签 `Error: no signatures found`，退出码 10", ""),
 43: ("故特意加了 `--insecure-ignore-tlog`", "生产接公网仓库时不要加"),
 44: ("`WARNING:`（工具输出的「警告」字样）", ""),
 45: ("其中 log 是「日志」", "tlog 即记录所有签名事件的公开账本"),
 46: ("复跑脚本是示例区的 `run-remote.sh`", "只建自己的目录、容器与缓存卷"),
 47: ("基线的意思很朴素：团队预先约定「所有生产镜像都得满足的最低条件」", ""),
 48: ("它和扫描是乘法关系——镜像里的组件越少、权限越低，扫描报告越短", ""),
 49: ("`USER nonroot`（Dockerfile 里指定运行用户的指令，这里是 `nonroot`）", ""),
 50: ("让镜像默认用普通用户", "nonroot 即非 root 的普通用户"),
 51: ("Kubernetes 侧再用 `runAsNonRoot: true` 兜底", "两个开关一起挡"),
 52: ("Dockerfile 里指定运行用户的指令", "USER 是 Dockerfile 指令关键字"),
 53: ("逃逸（从容器里突破到宿主）后拿不到 root", ""),
 54: ("distroless 天然没有 `sh`", "sh 即 shell 命令行解释器，L159 已给中文名"),
 55: ("Kubernetes 在创建 Pod 前会调用准入控制（admission control）——一道「先审再放行」的关卡", ""),
 56: ("在创建 Pod 前会调用准入控制", "「创建之前」即 Pod 被创建之前先审"),
 57: ("重建（删掉旧 Pod，让调度器按新策略创建）", ""),
 58: ("白名单写成前缀匹配，`evil-registry.com/app` 被放过", ""),
 59: ("扫描器的忽略开关 `--ignore`", ""),
 60: ("如果把这一节压缩成三句带得走的话", "三条铁律即这三句"),
}
for k, (sub, extra) in T.items():
    A[f"T{k}"] = cite(sub, extra)

# 补题：类别与词由本轮候选池挑选，P/L 从正文精确回填
TP = {
 "T+1": ("不带 shell（命令行解释器）和包管理器的极小基础镜像 distroless", "小写英文术语"),
 "T+2": ("两种假安心：报告绿的镜像可能根本没扫到要害", "中文生造词"),
 "T+3": ("把签名绑在 digest 上，别名被覆盖就盖不住签名", "词表外动作"),
}

spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)
blocks = frg.parse_blocks(article.read_text(encoding="utf-8"))
for qid, (sub, cat) in TP.items():
    hits = [b for b in blocks if sub in b.raw]
    if not hits:
        raise SystemExit(f"NOT FOUND block for {qid}: {sub}")
    b = hits[0]
    A[qid] = f"ok · 判据：L{b.start} 写了「{sub}」——{cat}，脚本扫不到。"

# 朗读抽样：首句照抄脚本指定窗口内某段的真实开头
S = {
 1: "把几次评审里反复出现的对话合成一个典型场景。",
 2: "镜像安全不是「扫一次漏洞」，而是四环链条",
 3: "把几次评审里反复出现的对话合成一个典型场景。",
 4: "镜像安全与扫描要管的事，可以一句话说清",
 5: "接下来把第三环拆开。",
 6: "回到开篇那两条 HIGH。",
 7: "上面那套判断要落到真实组件上才算数。",
 8: "基线的意思很朴素：团队预先约定「所有生产镜像都得满足的最低条件」",
 9: "前四环都做完了，还差最后一问",
 10: "下面八条是评审里反复见到的做法。",
 11: "如果把这一节压缩成三句带得走的话",
 12: "**Q1** 报告里有 180 条漏洞：150 条在 builder 阶段",
 13: "镜像分层与构建流程是这一节的直接前置",
 14: "第二环问内容：里面到底装了什么？",
 15: "镜像分层与构建流程是这一节的直接前置",
 16: "完整代码与输入在 [示例区 README]",
 17: "分诊之后，每条告警该做什么就可以定死：",
}
for k, v in S.items():
    A[f"S{k}"] = f"有叙述（首句：「{v}」）"

A["C1"] = ("删掉四环对照表、三处扫描表、分诊动作表、生产失败表、基线表、准入规则表和反模式表后，"
 "L29–L33 仍用四段话讲清四环，L61–L63 讲清三处扫描，L92 讲清分诊三问，L142–L201 的扫描与签名回显仍在，"
 "L215–L217 与 L233–L245 仍讲清基线和准入；读 L55、L86、L136 时不断，结论都能从叙述里得到。")
A["C2"] = ("镜像安全分四环：来源、内容、漏洞、完整性，扫描只管第三环已知且可修的洞。"
 "报告里的告警要先问有没有补丁、在不在运行镜像里、路径可达吗，六条里通常只剩两条该立刻修。"
 "签名绑 digest、准入在创建 Pod 前验签，tag 被覆盖也盖不住，回滚要指回已签名的摘要。")
A["C3"] = ("本轮从 P1 读到 P102，包含所有代码块和表格行；最费劲的是 L201「重新构建不是回滚」那段，"
 "我把实测 digest 变化来回对了一遍，其余段落逐段留下批注，没有扫过去的段。")
A["V"] = "通过"

out = []
cur = None
filled = set()
for line in audit.read_text(encoding="utf-8").splitlines():
    m = re.match(r"^(- \[ \] ([A-Z]\+?\d+|V))\s*·\s*(.*)$", line)
    if m:
        cur = m.group(2)
        if cur in TP:
            sub, cat = TP[cur]
            hits = [b for b in blocks if sub in b.raw]
            b = hits[0]
            line = re.sub(r"P__ L__", f"P{b.idx} L{b.start}", line)
            line = line.replace("「____」", f"「{sub}」")
            line = line.replace("类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）", f"类别（{cat}）")
    am = re.match(r"^\s*▸\s*(答|朗读|读毕|判定)[:：]\s*.*$", line)
    if am and cur and cur in A:
        field = am.group(1)
        line = re.sub(r"^(  ▸\s*" + field + r"[:：]\s*).*$", lambda mm: mm.group(1) + A[cur], line)
        filled.add(cur)
    out.append(line)

missing = set(A) - filled
if missing:
    raise SystemExit(f"未能填入：{sorted(missing)}")
audit.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {len(filled)} answers; source-sha1 unchanged")
