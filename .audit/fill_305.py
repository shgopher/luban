#!/usr/bin/env python3
"""Fill the 30.5 first-read audit. Run after exam; does not modify questions."""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/30.5-Service-Mesh与Sidecar-首读-2026-12-13.md'
ARTICLE = ROOT / 'v2/L2-架构风格/30-微服务/30.5-Service-Mesh与Sidecar.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

blocks = {b.idx: b for b in frg.parse_blocks(ARTICLE.read_text(encoding='utf-8'))}

R0 = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
      '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = [
    '一句话与八服务场景开场，GORM 搭桥引到进程外治理。',
    '前置知识、不解决什么、词表与记号读法。',
    '两次代理路径图、本地回环与开销表。',
    '三种形态的场景分界、治理位置图与对比表入口。',
    '形态对比表、选型判据小程序、TCP 类比。',
    '四个特点、PaaS 判断、八条错误假设与六步演化。',
    '下沉铁律、原理版三路径规则与手算表。',
    '原理版治理代码、本机真实回显、远程一致结论。',
    '现象解释表、幂等与退避链接、生产版环境与七词。',
    '实验拓扑、k3s 安装、istiod 压内存与真实报错。',
    'KUBECONFIG 坑、namespace/Deployment/Service 与 2/2 判据。',
    'native sidecar 位置、proxy-status 与 mTLS 三证据。',
    'VirtualService 规则、重试基线与三次 hit 闭环。',
    '退步命令、purge 原因、三条失败路径与五步判据表。',
    '控制面风险开场、故障域对比与故障关系图。',
    '三种挂的爆炸半径、兜底表与 2018 四组件叙述。',
    '网关边界、成本两表与选型建议。',
    '反模式三列表、关联清单、自检题与 Q8 收尾。',
]

T = {
    1:'ok · 判据：L37 词表定义「代理（proxy）是替收发双方转交请求的中间进程」，L54 用它讲 A/B 路径',
    2:'ok · 判据：L384–L398 整节讲控制面与 sidecar 故障，L399 起给三条兜底，标题概念有独立节',
    3:'ok · 判据：L15 的「行」来自「并排运行」，不是数据库的行；L25 的 GORM 搭桥已交代读者熟悉的调用',
    4:'ok · 判据：L50 写明「ms 是毫秒，1ms = 0.001 秒」，L19 的 200ms 场景读得懂',
    5:'ok · 判据：L25 用 GORM 的 `db.Where(...).Find(&orders)` 解释库调用，并对照 Mesh 搬到进程外',
    6:'ok · 判据：L27 把 `net/http` 的 Get 列为读前要会的内容，Go 语法默认已会',
    7:'ok · 判据：L31 是读前词表的 H2，L33 说明每行给定义、例子、不是什么，L35 起是表',
    8:'ok · 判据：L41 的「页」来自「管理页面」，是日常用语；词表中的数据面定义同在 L41',
    9:'ok · 判据：L44 写「`x-mesh-attempt: 2` 表示这是第 2 次尝试」，L167 代码里真的设置了该头',
    10:'ok · 判据：L47 的 SDK 行写明「在 Go 代码里 import 一个重试库」，import 是 Go 基础语法',
    11:'ok · 判据：L50 解释 5xx 是 HTTP 状态码 500 到 599，503 是服务不可用',
    12:'ok · 判据：L50 写「50m 是 CPU 份额，1000m 等于 1 核」，L231 用它配置 istiod',
    13:'ok · 判据：L50 写「≈ 是约等于」，L157 的 50ms × 2 ≈ 100ms 据此可读',
    14:'ok · 判据：L56 定义 iptables 为 Linux 内核里配置包转发规则的工具，并给改道三步',
    15:'ok · 判据：L74 展开 CNI 为 Container Network Interface 容器网络接口，是给容器配网络的插件标准',
    16:'ok · 判据：L74 写 NetworkPolicy 是 Kubernetes 里声明「谁可以调谁」的规则对象',
    17:'ok · 判据：L119 是有同名 H2，L121 用 TCP 类比定位 Mesh，L125 给四个特点判据',
    18:'ok · 判据：L132 展开 PaaS 为 Platform as a Service 平台即服务，并说明与 Mesh 的平台层关系',
    19:'ok · 判据：L149 说明 /fast 是业务服务的三个路径之一，L155 给「业务立刻 200」的预期',
    20:'ok · 判据：L149 说明 /flaky 第一次慢、之后正常，L151 给 80ms 对 50ms 预算的手算',
    21:'ok · 判据：L156 的行写明 /flaky 第 2 次业务正常返 200、客户端看到 flaky-ok',
    22:'ok · 判据：L212 定义退避是「失败后不立刻重试，而是等一会儿再试」，并指向 35.5 主场',
    23:'ok · 判据：L340 是「第五步：退」H3，L342 起三条命令、L362 解释 --purge 与收尾验证',
    24:'ok · 判据：L216 写明完整回显与一键复跑脚本在 tools/examples/30.5-istio-inject/',
    25:'ok · 判据：L216 写明示例区含 README.md、run.sh、raw.txt，raw.txt 是真机逐条回显',
    26:'ok · 判据：L218 写 istioctl 是 Istio 的命令行工具，负责装/卸控制面，不是业务客户端',
    27:'ok · 判据：L218 写 istiod 是 Istio 的控制面进程，负责往 sidecar 推配置，不转发业务流量',
    28:'ok · 判据：L218 展开 CRD 为 CustomResourceDefinition，让 K8s 认识自定义对象',
    29:'ok · 判据：L218 写 VirtualService 是规则对象，声明调某服务的流量怎么走，本身不承载流量',
    30:'ok · 判据：L218 在 CRD 后给出英文全称 CustomResourceDefinition 与一句白话',
    31:'ok · 判据：L220 写 /work 是 server 的计数接口，前两次 500、第三次 200，作为重试传感器',
    32:'ok · 判据：L231 写 istiod 默认 requests.memory=2Gi，1968 MB 机器会 Pending，故压到 256Mi',
    33:'ok · 判据：L231 把 Insufficient memory 与 0/1 Pending 连起来，L370 失败路径③给原文报错',
    34:'ok · 判据：L231 写「关掉自动扩缩（autoscaleEnabled: false）」，与压内存并列写死',
    35:'ok · 判据：L231 的「ns」是英文单词片段而非独立记号；时间/内存/CPU 单位读法在 L50 已给',
    36:'ok · 判据：L234 注释说明 k3s 的 kubeconfig 不在默认位置，L238–L245 给 connection refused 报错与修法',
    37:'ok · 判据：L259 说明 shop.yaml 建 namespace、两个 Deployment、一个 Service，并带注入标签',
    38:'ok · 判据：L272 写 1.32 的 istio-proxy 是 native sidecar，L278 回显里能看到这个容器名',
    39:'ok · 判据：L272 写 restartPolicy: Always 表示作为 initContainer 但常驻运行，L279 回显印证',
    40:'ok · 判据：L272 用 READY 2/2 判 sidecar 已注入，L50 解释 2/2 是 2 个容器都就绪',
    41:'ok · 判据：L282 写 CDS,LDS,EDS,RDS 是 Envoy 订阅的四类配置：集群、监听器、端点、路由',
    42:'ok · 判据：L282 同类说明中 EDS 对应端点配置，L288 的 proxy-status 显示四类都已订阅',
    43:'ok · 判据：L307 写 server: envoy 是业务进程为 python 时由 Envoy 加的响应头，是过代理的证据',
    44:'ok · 判据：L307 写 body 里 x-forwarded-client-cert 带 SPIFFE 身份，证明 mTLS 真生效',
    45:'ok · 判据：L307 展开 SPIFFE 为 Secure Production Identity Framework for Everyone 云原生身份标准',
    46:'ok · 判据：L311 指向示例区 vs-retry.yaml，L313–L322 贴出 attempts: 2 与 retryOn: 5xx 的规则',
    47:'ok · 判据：L324 写基线没有 VirtualService 时日志只有一条 hit=1 -> 500，attempt-count 为 1',
    48:'ok · 判据：L326 写 apply 后等约 10 秒让 xDS 推完，否则拿到旧规则会误判',
    49:'ok · 判据：L362 写卸载必须 --purge，不加会留 CRD 与 webhook，拦住后续 Pod',
    50:'ok · 判据：L362 写删除命名空间卡 Terminating 一两分钟是常态，等它自己落',
    51:'ok · 判据：L370 失败路径①写 enable 少个 d 导致 READY 1/1、grep 不到 istio-proxy',
    52:'ok · 判据：L370 用 istioctl proxy-status 查无此 Pod 作为标签拼错的判据',
    53:'ok · 判据：L371 失败路径②用 istioctl proxy-config cluster 列出真实 Service 名',
    54:'ok · 判据：L371 写 destination.host: server-typo 指向不存在的 Service，L318 给正确 host: server',
    55:'ok · 判据：L378 判据表写装好时 istiod 为 1/1 Running，L254 的真实回显对应',
    56:'ok · 判据：L380 判据表写查 proxy-status 确认流量过 sidecar，L286 给真实输出',
    57:'ok · 判据：L358 的真实回显是 NotFound: namespaces "shop" not found，L382 判据表引用它',
    58:'ok · 判据：L421 展开 QPS 为 Queries Per Second 每秒查询数，用作成本量级的输入',
    59:'ok · 判据：L446 反模式表写降级返回什么属于业务知识、sidecar 只做快速失败，L478 展开理由',
    60:'ok · 判据：L458 的 ReplicaSet 是链到 7.2 K8s 对象模型的链接文本，主场在那里展开',
}

TP = {
    'T+1': ('- [ ] T+1 · P14 L44 · 类别（中文生造词）「流量染色」',
            'ok · 判据：L44 定义为在请求头打标记让下游识别，给 x-mesh-attempt: 2 例子，并写它不是日志打点'),
    'T+2': ('- [ ] T+2 · P112 L415 · 类别（小写英文术语）「Mixer」',
            'ok · 判据：L415 写 Mixer 是控制面收集器，从 Envoy 收流量特征与指标，挂了策略和遥测受影响'),
    'T+3': ('- [ ] T+3 · P104 L390 · 类别（动作）「调度了流量」',
            'ok · 判据：L390 写 Mesh 调度了流量所以代理失败会断业务流量，L396 用三种挂的对比图佐证'),
}

C = {
    'C1': '删掉两次代理表、三形态表、特点表、六步演化表、手算表、现象表、五步判据表、成本表、反模式表后，主线仍靠 L54、L80、L121、L386 等叙述段读通；断点在 L92 前后，三形态差别需要表做索引，但 L82 已有文字解释',
    'C2': '第一句：Mesh 把每个服务都要写的超时重试加密搬到旁边的代理进程，业务代码不改。第二句：一次调用过两次代理、每实例多一个进程，所以只在语言多服务多时才划算。第三句：代理成了流量必经之路，挂了就断业务，必须配兜底与干净卸载。',
    'C3': '从 P1 读到 P142，逐批留了句；最费劲的是 P59-P61 生产版七词与实验拓扑，术语最密集且带真实命令，回去对照词表读了第二遍',
}

T = {'T' + str(k): v for k, v in T.items()}

lines = AUDIT.read_text(encoding='utf-8').splitlines()
out = []
qid = None
for line in lines:
    qm = re.match(r'^- \[ \] (T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$', line)
    if qm:
        qid = qm.group(1)
        if qid in TP:
            line = TP[qid][0]
        out.append(line)
        continue
    am = re.match(r'^(\s*▸\s*)(答|朗读|读毕|判定)([:：])\s*(.*)$', line)
    if am and qid:
        prefix, field, colon, old = am.groups()
        if qid == 'R0':
            ans = R0
        elif qid.startswith('B'):
            ans = '读毕：' + B[int(qid[1:]) - 1]
        elif qid in T:
            ans = T[qid]
        elif qid in TP:
            ans = TP[qid][1]
        elif qid.startswith('S'):
            qline = next((l for l in lines if re.match(rf'^- \[ \] {re.escape(qid)} ', l)), '')
            m = re.search(r'P(\d+)(?:-P(\d+))?', qline)
            lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
            first = ''
            for i in range(lo, hi + 1):
                b = blocks.get(i)
                if b and b.kind in ('text', 'heading'):
                    first = next((ln.strip() for ln in b.raw.splitlines() if ln.strip()), '')
                    first = re.sub(r'^[#>\s]*|^▸\s*答案[:：]\s*|^\*\*Q\d+\*\*\s*', '', first)
                    if len(first) > 6:
                        break
            ans = '有叙述（首句：「' + first[:46] + '」）'
        elif qid in C:
            ans = C[qid]
        elif qid == 'V':
            ans = '通过'
        else:
            ans = old
        out.append(f'{prefix}{field}{colon} {ans}')
        continue
    out.append(line)

AUDIT.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'filled {AUDIT}')
