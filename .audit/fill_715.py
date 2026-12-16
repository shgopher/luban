#!/usr/bin/env python3
"""填入 7.15 首读工件答案；只填空行，不改题目。"""
import importlib.util
import sys
from pathlib import Path

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

AUDIT = Path("/Users/shgopher/Desktop/family/luban/.audit/7.15-监控与日志-首读-终稿-2026-12-15.md")

answers = {
    "R0": "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。这一轮按这个人判。",
}

batch_texts = [
    "P2-P9 用一句话合同与两条工单开场：top 报错查错方向、写文件却 logs 空，收尾列四个问题。",
    "P10-P17 交代前置五个词、GORM 搭桥与不解决的范围，把读者锚在已有知识上。",
    "P16-P25 给出观测链路地图与两张图，先讲按 URL 选后端、Prometheus 独立抓取、日志主路与旁路。",
    "P26-P33 拆开监控一节：metrics-server 是独立 Pod，APIService 只注册路由，kubelet 才是数据上游。",
    "P34-P41 列出手工搭集群的 requestheader / proxy-client 参数，并说明它们只做验证证书与传身份两件事。",
    "P42-P49 讲 custom metrics：累计计数器要 rate 折算，m 是千分之一，AverageValue 与 Value 的目标口径不同。",
    "P50-P57 用 USE / RED 的对象差异给出选型口诀，点明框架选错时曲线没有决策价值。",
    "P58-P65 从 stdout 主路讲到 cluster-level logging、轮转与保留、三种收集方案与 sidecar 两份磁盘。",
    "P66-P73 原理版先手算再给 Go 代码，远程 Docker 跑出路径选择、量纲换算与日志量级三行真实输出。",
    "P74-P81 生产版钉死版本与环境，先复现 Metrics API 未注册的失败，再证明日志写文件时 kubectl logs 为空。",
    "P82-P89 给出节点落盘文件、sidecar 两份副本、磁盘回显，并写清可退命令但不执行。",
    "P90-P97 反模式表把九种错法接到对应修法，三条铁律把路径、量纲、总量顺序收束。",
    "P98-P105 关联段先讲阅读顺序，再给三条链接；自检 Q1 考 top 报错先查哪一层。",
    "P106-P113 Q2 到 Q5 分别考量纲与累计值、写文件修法、轮转与总量、两条指标链的故障域。",
    "P114-P116 Q5 答案收尾强调两条监控路径互不影响，分隔符与目录注释不是正文。",
]
for i, text in enumerate(batch_texts, 1):
    answers[f"B{i}"] = text

t = {
    1: "ok · 判据：L15 一句话合同写出指标两条路（聚合层代理与独立抓取）和日志一条主路（stdout→节点文件→agent）。",
    2: "ok · 判据：L60 写「metrics-server 是一个独立部署的 Pod，通过 APIService 注册到 apiserver 后面」。",
    3: "ok · 判据：L52 写「自己定时去 Pod 的 /metrics 地址拉数据，拉完存自己的时序数据库」。",
    4: "ok · 判据：L15 实际用的是「搞反」，指把两条链路的边界认错；全文未使用「去重」这个动作，候选为误扫。",
    5: "ok · 判据：L17 写「原始回显见 tools/examples/7.15-observability-logs/」，给出可点目录。",
    6: "ok · 判据：L19 标题「开篇：两条工单，两个查错方向」用具体工单开场，L21 与 L23 各给一条故障。",
    7: "ok · 判据：L21 写业务 Pod Running、kubectl get pods 正常，但 kubectl top pods 回 error: Metrics API not available。",
    8: "ok · 判据：L146 写「应用自己写进容器文件系统的 /app/app.log 不在这条链上，所以 kubectl logs 永远不会显示它」。",
    9: "ok · 判据：L110 写「501484m 是 501.484，单位是请求/秒，不是累计 501484 次请求」。",
    10: "ok · 判据：L33 用 GORM 的 db.Where(...).Find(&pods) 搭桥，说明 kubectl top 也是按 URL 条件取对象。",
    11: "ok · 判据：L50 写 /apis/metrics.k8s.io/v1beta1/... 归 metrics-server 管，其余路径由 apiserver 自己处理。",
    12: "ok · 判据：L50 定义 APIService 是「告诉 apiserver 某组 API 由谁提供」的对象。",
    13: "ok · 判据：L58 标题点出聚合层不是 apiserver 的一部分，L60 说明 metrics-server 是独立 Pod 注册进来的后端。",
    14: "ok · 判据：L62 写 kubectl top 报 Metrics API not available 说明聚合层后面的指标后端不可用。",
    15: "ok · 判据：L68 的 APIService 字段写 service.name=metrics-server、namespace=kube-system、port=443。",
    16: "ok · 判据：L80 写「CPU（Central Processing Unit，中央处理器）与内存两类资源指标」，缩写已展开。",
    17: "ok · 判据：L80 写「QPS（Queries Per Second，每秒查询数）不由它提供，要另接 custom metrics adapter」。",
    18: "ok · 判据：L86 标题「手工搭集群时 apiserver 要带哪些参数」，L88 说明少配会导致 Available=False。",
    19: "ok · 判据：L88 写「少配下面这些参数，metrics-server 可能起来了却永远 Available=False」。",
    20: "ok · 判据：L97 表格写 --proxy-client-cert-file / --proxy-client-key-file 是 apiserver 访问后端的客户端证书与私钥。",
    21: "ok · 判据：L98 表格写 --enable-aggregator-routing 按 APIService 的 Endpoints 直连后端 Pod。",
    22: "ok · 判据：L102 写 Available=False 时 message 会是 no endpoints（后端没起来）或 x509（证书链没对上）。",
    23: "ok · 判据：L104 标题「m 是量纲，不是累计值」，L110 用 Quantity 与 1500m=1.5 解释 m。",
    24: "ok · 判据：L106 写 custom.metrics.k8s.io 由 custom metrics adapter 提供，adapter 再去 Prometheus 查。",
    25: "ok · 判据：L110 写「后缀 m 是 milli，也就是千分之一；1500m 就是 1.5」。",
    26: "ok · 判据：L125 写「maxReplicas（最大副本数上限）」，并说明单调递增会扩到上限且迟迟不缩。",
    27: "ok · 判据：L125 用「每实例 100」解释副本口径，L326 写「额外副本，也就是多存的那一份额外日志」。",
    28: "ok · 判据：L129 标题点出别混用，L131 写先问被观察对象是资源还是服务。",
    29: "ok · 判据：L133 写「USE 面向资源，三个字母分别指 Utilization、Saturation、Errors」并给中文解释。",
    30: "ok · 判据：L144 标题「stdout 是起点，节点文件才是真相」，L146 展开运行时落盘与 kubectl logs 读该文件。",
    31: "ok · 判据：L146 写 kubectl logs 发请求给 kubelet，kubelet 读的就是运行时写在节点上的日志文件。",
    32: "ok · 判据：L148 写 kubelet 默认 containerLogMaxSize=10Mi、containerLogMaxFiles=5，管的是每容器最多 5 个文件。",
    33: "ok · 判据：L155 表格写 sidecar tail -f 转发是「应用写共享文件 → sidecar 读文件并写自己 stdout → 运行时再落一份」。",
    34: "ok · 判据：L158 写应用写 /data/app.log 是节点一份，sidecar stdout 又生成一份 JSON 文件，实测 360 B 与 1157 B。",
    35: "ok · 判据：L170 手算表写 /apis/metrics.k8s.io/v1beta1/nodes 前缀匹配聚合 API 组，结果 metrics-server (aggregated)。",
    36: "ok · 判据：L171 手算表写 /api/v1/namespaces/default/pods 不属于任何聚合组，结果 kube-apiserver (local)。",
    37: "ok · 判据：L172 手算表写 501484m 在 m=1/1000 下是 501.484 req/s，目标 100 时约 5.015x。",
    38: "ok · 判据：L194 写在远程 Docker 里用 golang:1.24-alpine 跑 go vet 与 go run，并给出镜像钉死版本。",
    39: "ok · 判据：L194 写用 golang:1.24-alpine 跑「go vet（Go 自带的静态检查命令）与 go run」，输出见 principle-raw.txt。",
    40: "ok · 判据：L208 写环境为 kind 双节点集群 d78，控制面容器 d78-control-plane，节点 d78-worker。",
    41: "ok · 判据：L208 写「日志 Pod 用 busybox:1.36」，镜像版本已钉死。",
    42: "ok · 判据：L221 写 kind 清单默认校验 kubelet 证书，所以额外加 --kubelet-insecure-tls，生产要用正规证书。",
    43: "ok · 判据：L230 写 kubectl top nodes 现在能给出真实数值，kubectl get --raw 也能返回 JSON，原始回显在 raw.txt。",
    44: "ok · 判据：L230 写稳定的字段形状包括 apiVersion: metrics.k8s.io/v1beta1 与 cpu/memory。",
    45: "ok · 判据：L232 标题「失败路径二：应用写文件，kubectl logs 是空的」，L234 给出两个 Pod 的复现方法。",
    46: "ok · 判据：L232 标题点出「是空的」，L256 用第三条回显证明 sidecar 的 app 容器 logs 为空。",
    47: "ok · 判据：L234 写 sidecar 容器用 tail -n+1 -f 把文件重放到 stdout。",
    48: "ok · 判据：L234 的「重放」指 tail -n+1 -f 从第一行开始把文件内容再输出一遍，L250 的 sidecar-source 输出与它对上。",
    49: "ok · 判据：L260 写「UID，对象在集群里的唯一标识符」，并给出它在日志路径里的位置。",
    50: "ok · 判据：L279 写 du -sh /var/log/pods 当时是 1.7M，强调只是小样本、不能当总量。",
    51: "ok · 判据：L279 写「完整回显见 raw3.txt」，指向示例区真实文件。",
    52: "ok · 判据：L281 标题写「命令写清，但本次不执行」，L293 明确两条回退命令本次未执行、远程对象保留。",
    53: "ok · 判据：L283 列回退对象时写 kube-system 中的 metrics-server Deployment、Service、APIService 等本次新建对象。",
    54: "ok · 判据：L283 写「ClusterRoleBinding（集群角色绑定，把集群级权限绑给身份的对象）」。",
    55: "ok · 判据：L303 反模式表写「用 rate(...[2m]) 折成速率，adapter 再返回给聚合层」作为可执行修法。",
    56: "ok · 判据：L308 反模式表写只依赖 10Mi 轮转的危害，并给出 containerLogMaxFiles 与 agent 保留策略。",
    57: "ok · 判据：L311 标题「三条铁律」，L313 说明它们是排障时先走哪一步的顺序，L315-L319 给出三条。",
    58: "ok · 判据：L326 把「额外副本」解释为「多存的那一份额外日志」，不是抽象词。",
    59: "ok · 判据：L333 自检 Q2 写 target.type: AverageValue、averageValue: 100，L121 解释 AverageValue 是每个 Pod 的目标值。",
    60: "ok · 判据：L121 YAML 注释写「每个 Pod 的目标值；写成 Value 则是整组 Pod 的总目标」。",
}
for k, v in t.items():
    answers[f"T{k}"] = v

answers["T+1"] = "ok · 判据：小写英文术语 agent 在 L150 写「节点 agent：在每个节点上跑一个 DaemonSet……让 agent 读 /var/log/pods 下的文件」，给了最小定义。"
answers["T+2"] = "ok · 判据：中文生造词「聚合层代理」在 L15 与 metrics-server / adapter 并列，L50 进一步说明聚合层按路径把请求转给注册后端。"
answers["T+3"] = "ok · 判据：动作「独立抓取」在 L52 写「自己定时去 Pod 的 /metrics 地址拉数据，拉完存自己的时序数据库」，给了三步内的具体动作。"
answers["T+4"] = "ok · 判据：记号 P99 在 L139 写「第 99 百分位响应时间」，给了具体中文名与量纲。"

s_quotes = {
    1: "小林值夜班，先收到一条工单",
    2: "指标有两条路",
    3: "小林值夜班，先收到一条工单",
    4: "先把两条链路压成四行字",
    5: "小林的错误不在",
    6: "资源指标只回答",
    7: "指标一旦能取到",
    8: "第二条工单的根因现在可以说清了",
    9: "生产集群还没装好时",
    10: "原理版只解释规则",
    11: "看过真实回显之后",
    12: "把三条判断带走",
    13: "读到这里，把三条引用各放回它的位置",
    14: "**Q1** `kubectl get pods` 正常",
    15: "新建两个 Pod：`log-stdout` 同时往 stdout",
    16: "它们都是监控，但取数路径不同",
    17: "资源指标只回答",
    18: "返回值长这样：`501484m`",
}
for i, quote in s_quotes.items():
    answers[f"S{i}"] = f"有叙述（首句：「{quote}」）"

answers["C1"] = (
    "删掉 L90-L98 的 apiserver 参数表、L137-L140 的 USE/RED 表、L152-L156 的日志方案表、"
    "L168-L172 的手算表与 L299-L309 的反模式表后，L60-L84、L131-L135、L146-L150、"
    "L164-L172 与 L297 的连续叙述仍能把聚合层、量纲、日志主路、路径选择和修法讲通；"
    "断的只是取值索引，不是论证。"
)
answers["C2"] = (
    "指标要么经过 apiserver 的聚合层转给 metrics-server 或 custom adapter，要么由 Prometheus 自己拉 /metrics；"
    "m 是千分之一，501484m 是每秒 501.484 个请求，HPA 按速率而不是累计值算。"
    "日志从应用 stdout 起步，由运行时写到节点文件，kubectl logs 读那个文件，agent 再把它送到独立后端。"
)
answers["C3"] = (
    "本轮从 P1 逐段读到 P116，按 B1 到 B15 每批留一句，没有跳读；"
    "最费劲的是 P74-P76 的真实回显段——同一组 Pod 有四条不同 logs 输出，"
    "我回到 raw2.txt 逐行对过才确认 app 容器为空、sidecar 容器有 20 行。"
)
answers["V"] = "通过"

text = AUDIT.read_text(encoding="utf-8")
lines = text.splitlines(keepends=True)
cur = None
filled = set()
out = []
for line in lines:
    qm = frg.QID_RE.match(line.rstrip("\n"))
    if qm:
        cur = qm.group(1)
    am = frg.ANSWER_RE.match(line.rstrip("\n"))
    if am and cur and cur in answers:
        field = am.group(1)
        if field == "判定":
            field = "判定"
        out.append(f"  ▸ {field}：{answers[cur]}\n")
        filled.add(cur)
    else:
        out.append(line)

AUDIT.write_text("".join(out), encoding="utf-8")
missing = sorted(set(answers) - filled)
print(f"filled={len(filled)} missing={missing}")
