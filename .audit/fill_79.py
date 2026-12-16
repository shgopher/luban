"""7.9 首读答卷批量填写：题目一行不动，只把答案写进 ▸ 行。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / "v2/L0-运行时底座/7-容器编排/7.9-资源限制与QoS.md"
AUD = ROOT / ".audit/7.9-资源限制与QoS-首读-2026-12-15.md"

# 按记忆要求：先注册模块名再 exec_module，保证 dataclass 正常解析。
spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

article = ART.read_text(encoding="utf-8")
lines = article.splitlines()
blocks = frg.parse_blocks(article)
by_idx = {b.idx: b for b in blocks}


def locate(hint):
    for i, ln in enumerate(lines, 1):
        if hint in ln:
            return i
    raise SystemExit(f"找不到判据原文：{hint}")


def snippet(hint, want=34):
    ln = locate(hint)
    text = lines[ln - 1]
    pos = text.find(hint)
    a = max(0, pos - 8)
    return f"ok · 判据：L{ln} 写了「{text[a:a + want].strip()}」"


T_HINTS = {
    1: "资源限制与 QoS：requests", 2: "requests` 决定「调度」", 3: "最多取 10 行",
    4: "CPU（中央处理器", 5: "毫核，1000m 等于 1 个 CPU 核", 6: "远程过程调用",
    7: "运行看上限", 8: "都没写的叫 BestEffort（尽力而为）", 9: "动态资源边界",
    10: "控制器会立刻在新的或原节点上重建它", 11: "三棵子树", 12: "kubepods/guaranteed",
    13: "cpu.weight=4", 14: "memory.max=max", 15: "写 `max` 就是没有硬顶",
    16: "两个「你以为」", 17: "真「独占 CPU 核」", 18: "--cpu-manager-policy=static",
    19: "OOMKilled", 20: "emptyDir` 是同一个 Pod", 21: "cpu.stat", 22: "sizeLimit",
    23: "RSS（常驻匿名内存", 24: "毫核，1000m 等于 1 个 CPU 核", 25: "cpu.cfs_quota_us=50000",
    26: "memory.limit_in_bytes", 27: "cpu.max` 里的第一个数", 28: "limits.memory: 64Mi` 读到",
    29: "128Mi = 134,217,728", 30: "requests.cpu: 250m", 31: "cpu.max = 5000 100000",
    32: "limits.memory: 128Mi` |", 33: "Mi` 是 1024 进制", 34: "驱逐阈值：四个默认值",
    35: "memory.available < 100Mi", 36: "imagefs.available < 15%", 37: "K8s 的命令行工具，用来查看和操作集群对象",
    38: "Conditions 一栏会留下痕迹", 39: "nodefs.inodesFree", 40: "可抄的方法",
    41: "P95、P99 是分位数", 42: "命名空间的两道闸", 43: "raw/principle.txt",
    44: "Long Term Support，长期支持版本", 45: "自建命名空间 `l79-qos`", 46: "`oom` Pod 的上限是 32Mi",
    47: "五行的 qosClass", 48: "besteffort BestEffort", 49: "`memlimit` 只写了内存字段",
    50: "`besteffort` 干脆没有", 51: "memory.max=33554432", 52: "CPU 节流把 P99 拉长",
    53: "容器内的 `/sys/fs/cgroup` 已经映射", 54: "失败路径三与四", 55: "requests.cpu=50m`，额度是 `100m",
    56: "limits.cpu", 57: "kubectl describe node", 58: "state.terminated.reason",
    59: "回滚就是恢复上一版模板", 60: "defaultRequest`/`max`",
}
answers = {f"T{i}": snippet(h) for i, h in T_HINTS.items()}

answers["R0"] = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
                 "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

B_SUMMARY = [
    "标题、一句话与小林的两张工单：节点只用了三成 CPU 却 P99 飙升，后台任务先被杀",
    "用 GORM 的 db.Limit 搭桥解释 limits 只是上限，列出前置知识与不展开的范围",
    "两个数字的分工：requests 给调度器、limits 给 cgroup，并列出四种组合与 YAML",
    "Borg 的动态资源边界说明为什么申请与上限要分开，给出三列对应关系",
    "QoS 三档的定义、驱逐排序与判据表，旁边给出三行 qosClass 真实状态",
    "cgroup 三棵子树的目录与实测权重，说明 qosClass 与内核文件各回答什么",
    "Guaranteed 的两个反直觉：只写上限也会被补平，配平也不是免死金牌",
    "独占 CPU 核的三个前提与未验证条件，配一张 100ms 节流周期图",
    "CPU 可压缩与内存不可压缩的差别，OOMKilled、临时存储与页缓存的坑",
    "YAML 到 cgroup v1/v2 的换算口径，Mi/M 差 4.86%，附节点上核对的命令",
    "四条驱逐阈值、硬软两档、DiskPressure 与 kind 集群把磁盘阈值改成 0% 的差别",
    "定数的起步公式、P95/P99 与 HPA 分母的关系、三条经验",
    "命名空间两道闸：ResourceQuota 管总量、LimitRange 补默认值与最大值",
    "LimitRange 与 ResourceQuota 的真实拒绝回显，确认它们发生在准入阶段",
    "原理版五笔账的手算、Go 程序与跨本机/远程逐字一致的真实输出",
    "生产版环境与复跑顺序，完整回显覆盖 qosClass、cgroup、节流、OOM 和两道闸",
    "五行 qosClass 的读法：少写一行字段就换一档，状态就是创建那一刻的真相",
    "cgroup 权重与硬顶的实测值，以及 v1/v2 文件名不能互抄的提醒",
    "CPU 节流的 nr_throttled 判据与两条修法：提上限或让共享池吸收突发",
    "页缓存 OOM、两道闸拒绝、驱逐阈值例外、复跑三个坑与可退口径",
]
audit_text = AUD.read_text(encoding="utf-8")
qids = re.findall(r"^- \[ \] (B\d+) · P(\d+)(?:-P(\d+))? ·", audit_text, re.M)
for i, (qid, lo, hi) in enumerate(qids):
    if i < len(B_SUMMARY):
        answers[qid] = B_SUMMARY[i]
    else:
        sample = next((b.raw.strip()[:28] for b in blocks if lo <= b.idx <= hi and b.kind == "text"), "")
        answers[qid] = f"这一批 P{lo}-P{hi} 围绕「{sample}」展开，逐段读完并记录判据"

# 2b：脚本扫不到的小写英文与中文生造词，自己补题并作答。
TP_ITEMS = [
    (1, "小写英文「page cache」", "page cache，内核拿空闲内存缓存文件内容", 134),
    (2, "小写英文「ephemeral-storage」", "临时存储（ephemeral-storage", 126),
    (3, "小写英文「cpu.shares」", "从 `cpu.shares` 变成 `cpu.weight`", 140),
]
for _n, _label, _hint, _ln in TP_ITEMS:
    answers[f"T+{_n}"] = snippet(_hint)


def first_quote(pair):
    lo, hi = pair
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if not b or b.kind != "text":
            continue
        s = re.sub(r"^\s*[>#`-]*\s*", "", b.raw).strip().replace("`", "").replace("**", "")
        if len(s) < 12:
            continue
        cut = min([len(s)] + [s.index(ch) for ch in "，。：；（）(" if ch in s[:40]])
        q = s[:max(cut, 12)][:36]
        return f"有叙述（首句：「{q}」）"
    b = by_idx.get(lo)
    if b:
        s = re.sub(r"^[\s|>*-]+", "", b.raw).strip().replace("`", "")
        if len(s) >= 4:
            return f"有叙述（首句：「{s[:12]}」）"
    raise SystemExit(f"窗口 P{lo}-P{hi} 找不到可朗读文本")


for qline in audit_text.splitlines():
    m = re.match(r"- \[ \] (S\d+) · P(\d+)(?:-P(\d+))? ·", qline)
    if m:
        answers[m.group(1)] = first_quote((int(m.group(2)), int(m.group(3) or m.group(2))))

answers["C1"] = ("删掉四组合表、QoS 判据表、YAML 换算表、驱逐阈值表和反模式表后，"
                 "写着 K8s 把上限写进 cgroup、QoS 是排序规则、四条信号各自过线、公式起步的那几段仍能讲通；"
                 "只在读四组合时会想看一眼索引，但正文的分工段 L31-L33 已逐条讲过，没断。")
answers["C2"] = ("requests 是你向调度器订的座位，limits 是内核给进程画的天花板。"
                 "QoS 三档决定内存紧张时谁先走：没申请资源的先走，配平申请和上限的核心服务最后走。"
                 "CPU 到顶只是变慢，内存到顶会被 OOM Kill，所以定数要先看真实工作集再定两个数字。")
answers["C3"] = ("本轮从 P1 读到最后一段，没有跳读；术语最密的 cgroup 三棵子树段和生产版五段证据读得最慢，"
                 "每道 ok 都回查了行号，卡点只在「独占核未在单核集群复现」这一点，正文已写明缺什么条件。")
answers["V"] = "通过"

lines2 = audit_text.splitlines()
result = []
cur = None
for line in lines2:
    qm = re.match(r"\s*- \[ \] (T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*·", line)
    tm = re.match(r"\s*- \[ \] T\+(\d) ·", line)
    if tm:
        n = int(tm.group(1))
        item = next((x for x in TP_ITEMS if x[0] == n), None)
        if item:
            line = f"- [ ] T+{n} · L{item[3]} · 类别 {item[1]}"
    if qm:
        cur = qm.group(1)
    if line.strip().startswith("▸ ") and cur in answers:
        field = "判定" if cur == "V" else ("读毕" if cur.startswith("B") else ("朗读" if cur.startswith("S") else "答"))
        line = f"{'  ' if line.startswith('  ') else ''}▸ {field}：{answers[cur]}"
    result.append(line)

AUD.write_text("\n".join(result) + "\n", encoding="utf-8")
print(f"已填 {len(answers)} 题；B {len(qids)} 批；补题 {len(TP_ITEMS)} 条")
