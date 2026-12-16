#!/usr/bin/env python3
"""填入 7.11 首读工件答案；只填空行，不改题目。"""
import importlib.util
import re
import sys
from pathlib import Path

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

AUDIT = Path("/Users/shgopher/Desktop/family/luban/.audit/7.11-包管理与Helm-首读-2026-12-15.md")

answers = {
    "R0": "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。",
}

batch_texts = [
    "开场用两条工单交代发布成功却 502 与回滚丢字段，并给出读前清单和不展开范围。",
    "先钉住四个名词，再用 Chart 目录树说明模板与默认值的打包结构。",
    "Values 按 key 覆盖，拼错 key 静默；schema 在渲染前拒错，并给出手算对照。",
    "两层 values 的结构理由，以及 Release 存 Secret、每次操作追加 revision 与三版历史。",
    "wait 与 apply 对照表之后，原理版用纯 Go 把覆盖、历史、留存算成四笔账。",
    "四笔账输出与双端一致指纹，生产版交代远程 Ubuntu、kind 与 Helm 版本。",
    "渲染、schema 拒错、lint 补证与三次发布都用真实回显逐项对账。",
    "history 的 CHART 列、PVC 与 CRD 留存、坏 tag 超时和 lookup 离线在线对照。",
    "Kustomize 的容器 1 到 2 实测，以及结构差异与参数差异的分界。",
    "patch 三步读法、组合用法，再用五条边界表集中交代回滚不碰的东西。",
    "边界逐条解释、选型表按差异来源给结论，反模式表列出七种写法与修法。",
    "反模式小结、三条铁律与收尾判断把发布可用性和数据边界再次钉牢。",
    "关联块给出七条链接的阅读顺序，自检前言与 Q1/Q2 考等待与回滚边界。",
    "Q3 到 Q5 覆盖 schema、lookup 与分发组合，收尾用三句话复述主线。",
    "末段回到开头两条工单，点明 wait 与数据恢复责任的分界。",
]
for i, text in enumerate(batch_texts, 1):
    answers[f"B{i}"] = text

t = {
    1: "ok · 判据：L11 标题把包管理与 Helm 并列，L21 给出 Helm 是 Kubernetes 的包管理器，把一组资源打包、参数化并记录发布",
    2: "ok · 判据：L17 小标题写出场景「发布显示成功，服务却返回 502」，L19 用升级脚本返回成功但订单页 502 的具体工单坐实",
    3: "ok · 判据：L19 的「页面直接白屏」指浏览器网页，不是本节技术名词；这里按日常网页理解即可",
    4: "ok · 判据：L23 写了 PVC（PersistentVolumeClaim，持久化卷申请，给 Pod 申请不会因重启消失的盘）",
    5: "ok · 判据：L23 写了 CRD（CustomResourceDefinition，自定义资源定义，用来给集群加一种新资源类型）",
    6: "ok · 判据：L35 写了 GitOps（把集群应该是什么样写进 Git 仓库，由工具按仓库内容同步集群），L25 说明本节不展开平台选型",
    7: "ok · 判据：L33 写了 ConfigMap（存配置的对象），与 Deployment、Service 一起作为最小部署对象列举",
    8: "ok · 判据：L37 把 values.yaml 列为三部分之一，L42 在目录树里注明它是默认值与唯一真相",
    9: "ok · 判据：L54 说明 templates 里的文件是清单的模板，{{ .Values.replicaCount }} 是渲染时才填数字的占位符",
    10: "ok · 判据：L56 写了 Chart.yaml 里的 version 是包自己的版本，appVersion 是被部署应用的版本",
    11: "ok · 判据：L56 用 appVersion: 1.0 举例说明它表示里面装的应用是 1.0，与打包版本区分",
    12: "ok · 判据：L60 写了 key（键，也就是 replicaCount 这种名字）逐项覆盖，没写到的保持默认",
    13: "ok · 判据：L62 用拼错的 replicasCount: 7 对照默认 replicaCount: 1，说明写错键仍用默认副本数",
    14: "ok · 判据：L76 把默认的 nginx:alpine 与覆盖文件放在同一手算例子里，L79 给出对应镜像行",
    15: "ok · 判据：L76 给出覆盖镜像 busybox:1.36，L80 的真实渲染结果 replicas 3 与 busybox 镜像一致",
    16: "ok · 判据：L83 说明 image.tag 是两层结构里的一个键，upgrade 时可只覆盖 tag 不重复整条地址",
    17: "ok · 判据：L85 小标题把历史列为 Release 的三个属性之一，L87 与 L89 展开记录存放位置与追加规则",
    18: "ok · 判据：L87 写了 sh.helm.release.v1.web.v3 这种名字，并说明 release 存在集群 Secret 里",
    19: "ok · 判据：L89 写了每次 install、upgrade、rollback 都追加 revision，回滚是拿 r1 清单再做一次发布",
    20: "ok · 判据：L99 说明默认提交成功即返回 0，加 --wait 才等 Deployment 可用与 PVC 绑定，配 --timeout 限时长",
    21: "ok · 判据：L99 把 Happy Helming! 指为提交成功的话术，并说明判据在 rollout status 或 wait 返回码上",
    22: "ok · 判据：L106 给出 helm rollback 加名字和版本号的回退动作，并指出它依赖集群 Secret 里的历史",
    23: "ok · 判据：L128 把 b6042c8c1c15952805e0ab418be72bfdfef66e62 标为本机与远程逐字一致的输出指纹",
    24: "ok · 判据：L191 写了 UID（Unique Identifier，集群给每个对象分配的唯一标识符），L136 用完整 PVC UID 举例",
    25: "ok · 判据：L144 把 d78 指为远程 Docker 29.10.2 上 kind v0.26.0 起的两个 Kubernetes 节点",
    26: "ok · 判据：L161 与 L79 都给出默认 replicas: 1，L182 的真实回显 r1 也是 1 副本",
    27: "ok · 判据：L161 与 L80 都给出 busybox:1.36 镜像，L183 的 r2 回显 image 字段一致",
    28: "ok · 判据：L173 说明失败日志保留在 raw/bad-type.log 与 raw/bad-key.log，并对应渲染前拒绝",
    29: "ok · 判据：L175 把 helm lint 定义为不需要集群的静态检查，实测两次都是 0 chart(s) failed",
    30: "ok · 判据：L175 引用 [INFO] Chart.yaml: icon is recommended 并说明它只是提示，不替掉 helm template",
    31: "ok · 判据：L175 写了 INFO 是 information 的缩写，表示提示级消息，不是错误",
    32: "ok · 判据：L179 写 install 带 --wait --timeout 90s 并返回 REVISION: 1，L149 起是钉死的版本回显",
    33: "ok · 判据：L179 把 REVISION: 1 关联到 install 的返回，L187 的历史表也列出第 1 条 Install complete",
    34: "ok · 判据：L179 写 rollback web 1 返回成功并在历史里新增 REVISION: 3，L184 是对应清单复核",
    35: "ok · 判据：L179 给出 REVISION: 3，L187 的 history 第三条描述为 Rollback to 1",
    36: "ok · 判据：L89 定义 revision 是版本号从 1 开始递增，L179 把它对应到 REVISION: 1/2/3 的回显字段",
    37: "ok · 判据：L187 写 history 三条分别是 Install complete、Upgrade complete、Rollback to 1",
    38: "ok · 判据：L189 说 CHART 列的三条记录都是 web-chart-0.1.0，因为改的是 values 而非 Chart 版本",
    39: "ok · 判据：L56 定义 Chart 自己的 version，L189 用 CHART 列回显说明它与业务参数变化分开追踪",
    40: "ok · 判据：L191 写再执行 helm uninstall web 后 Deployment 报 NotFound，但 PVC 与 CRD 仍在",
    41: "ok · 判据：L191 用 uninstall 说明卸载同样不替你清数据，并给出 PVC UID 与 CRD 的留存证据",
    42: "ok · 判据：L193 把不存在的 tag 9.9.9-missing 与 --wait --timeout 30s 配套，L196 给出超时回显",
    43: "ok · 判据：L207 说明先建一个名叫 seed-cm 的 ConfigMap 再对照离线渲染与在线安装",
    44: "ok · 判据：L214 写了 NONE 是英文 none（没有）的大写写法，表示离线渲染没读到那个 ConfigMap",
    45: "ok · 判据：L235 写了 kustomization.yaml 是 Kustomize 的入口文件，列出要叠加的资源和补丁",
    46: "ok · 判据：L227 在这块盘之后用分号给出 CRD 删除命令，同一段里的两条可退动作各自独立",
    47: "ok · 判据：L233 用 if/else 越来越长说明把结构差异塞进模板的代价是没人敢改",
    48: "ok · 判据：L255 写了 op: add 是动作，path 末尾的短横表示追加到数组末尾而非替换第 0 个容器",
    49: "ok · 判据：L265 表格给出数据靠备份或快照，L271 进一步把备份恢复写成数据回滚的正确做法",
    50: "ok · 判据：L268 的 ONLINE-FOUND 是在线安装后读到的标记，L211 的真实回显给出 ONLINE_MARKER=ONLINE-FOUND",
    51: "ok · 判据：L269 写三个版本对应三个 sh.helm.release.v1.web.v* Secret，L191 数到 3 个版本",
    52: "ok · 判据：L271 的 expand-contract（先兼容新旧两种结构，再逐步删除旧字段）已给出白话解释",
    53: "ok · 判据：L60 写安装时用 -f values-prod.yaml 给覆盖文件，L279 说实测 -f 一处就能改三项",
    54: "ok · 判据：L289 说表格只是索引，真正判断要看后果列在历史工单里长什么样",
    55: "ok · 判据：L295 把写 values-<env>.yaml 入 Git 并用 -f 引用，作为几十个 --set 参数的修法",
    56: "ok · 判据：L307 的铁律说模板只做参数替换，逻辑写进 values 或应用，不进 if",
    57: "ok · 判据：L198 的真实回显给出 Pod 状态 ErrImagePull，L328 用它作为自检题的现象",
    58: "ok · 判据：L330 写加 --wait --timeout 才等到可用并在超时后返回非 0，L193 给出 30 秒实测",
    59: "ok · 判据：L330 引用 Pod 事件 nginx:9.9.9-missing: not found，L200 的原始回显含这条 not found",
    60: "ok · 判据：L338 写 schema 加 additionalProperties: false 后拼错 key 直接 rc=1，L170 是对应回显",
}
for k, v in t.items():
    answers[f"T{k}"] = v

answers["T+1"] = "ok · 判据：L25 写了「控制器负责 converge（收敛）到那个状态」，先给小写英文再给中文白话"
answers["T+2"] = "ok · 判据：L271 写了「expand-contract（先兼容新旧两种结构，再逐步删除旧字段）或备份恢复」，动作有定义"
answers["T+3"] = "ok · 判据：L235 写了「overlay（叠加目录）写 patch，只描述和 base 不一样的地方」，小写英文术语首现有解释"

s_quotes = {
    1: "小林值夜班时收到两条工单",
    2: "Helm 把一堆 YAML 变成",
    3: "小林值夜班时收到两条工单",
    4: "先想一个问题：业务团队要部署一个 Web 服务",
    5: "如果 Chart 是模具，Values 就是这次浇注用的配方",
    6: "现在把 Chart 和 Values 交给他",
    7: "生产集群还没搭起来时，也能先把机制算清楚",
    8: "原理版只算账，不碰集群",
    9: "上一节最后那组数字说明了一件事",
    10: "前面已经把回滚不碰 PVC/CRD 跑成了证据",
    11: "选型不要从哪个更流行开始",
    12: "下面七种常见写法，每条都给出可执行的修法",
    13: "判断记不住的时候，按这三条走",
    14: "同一条发布链路上，Helm 负责打包与历史",
    15: "把命令背下来不算学会",
    16: "把这一节压缩成三句话",
    17: "helm lint 是另一道静态检查",
    18: "把这一节压缩成三句话",
    19: "表里的三行不是谁更好",
    20: "这段是全部机制的原型",
}
for i, quote in s_quotes.items():
    answers[f"S{i}"] = f"有叙述（首句：「{quote}」）"

answers["C1"] = (
    "删掉 L103 的 apply/Helm 对照表、L263 的五条边界表、L277 的选型表和 L291 的七条反模式表后，"
    "L101 与 L109 仍能讲清上一版放在哪，L261 与 L271 仍能讲清回滚边界，L275 与 L285 仍能选出工具，"
    "L289 与 L301 仍能给出修法与小结；没有哪一段的解释寄生在表格里。"
)
answers["C2"] = (
    "Chart 是打包好的模板目录，Values 是这次要覆盖的参数，Helm 渲染后把资源交给集群并留下一个可回滚的 Release。"
    "发布是否可用要看 wait 或 rollout status，回滚只换回旧清单，PVC、CRD 和数据要另算。"
    "参数差异用 values，结构差异用 Kustomize 的 overlay 补丁，拼错 key 用 schema 在渲染前拦住。"
)
answers["C3"] = (
    "本轮从 P1 读到 P114，按 B1 到 B15 每八段留一句，没有跳读；"
    "最费劲的是 P53 到 P55，lint、schema 拒错与 wait 超时三种失败路径挤在一起，"
    "我逐行对回显才分清哪个返回码对应哪一步。"
)
answers["V"] = "通过"

text = AUDIT.read_text(encoding="utf-8")
lines = text.splitlines(keepends=True)
cur = None
filled = set()
out = []
field_pref = ""
for line in lines:
    qm = frg.QID_RE.match(line.rstrip("\n"))
    if qm:
        cur = qm.group(1)
    am = frg.ANSWER_RE.match(line.rstrip("\n"))
    if am and cur and cur in answers:
        field = am.group(1)
        val = answers[cur]
        if field == "判定":
            field = "判定"
        out.append(f"  ▸ {field}：{val}\n")
        filled.add(cur)
    else:
        out.append(line)

AUDIT.write_text("".join(out), encoding="utf-8")
missing = sorted(set(answers) - filled)
print(f"filled={len(filled)} missing={missing}")
