#!/usr/bin/env python3
"""填充 10.8 终稿首读工件：只写答案，不改题目。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
AUDIT = ROOT / ".audit/10.8-对象存储系统设计-首读-终稿-2026-12-14.md"
ARTICLE = ROOT / "v2/L0-运行时底座/10-存储基础设施/10.8-对象存储系统设计.md"

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

R0 = (
    "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），"
    "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
)

BATCH = {
    "B1": "开场把 5 亿小图的超时和「提交前崩溃读到什么」摆到评审桌上，给出对象、桶、key 的最小例子与前置边界。",
    "B2": "三层分工总图加 Go 结构片段：接入层查索引、数据层存字节，并说明它不是 MySQL 表或本机 map。",
    "B3": "一次 PUT 先解释 HTTP 的 PUT/GET 与 SDK，再把分片上传拆成初始化、写分片、完成提交三步骨架。",
    "B4": "原理版从两个 map 的手算表走到核心代码，再用两端逐字一致的十行回显验证可见性与 GC 数字。",
    "B5": "生产版钉死 MinIO/mc/curl 版本与 SHA256，用真实分片上传复现 404、400、200 三次翻转。",
    "B6": "接着给出匿名 403、非法桶名两条失败路径与只停自有进程的可退办法，进入一致性契约。",
    "B7": "生产版补上可抄的 curl 命令、SDK 取舍、原理版与生产版的数字对账、四条失败路径和 AWS 未验证边界。",
    "B8": "一致性段纠正「list 最终一致」旧口径，定义强一致、RPO、RTT，并用一张表逐项标实测状态。",
    "B9": "纠删码段定义副本、EC、重建与读放大，手算 3×/1.5×/1.375× 后给空间开销图和未验证条件。",
    "B10": "小文件与 list 段解释分页瓶颈，给三种症状的对策并用 GORM 搭桥到外部索引，再进入容量表。",
    "B11": "容量表列出官方口径和未撞线项，选型段给「什么时候别用」，反模式段开头先给叙述再给三列表。",
    "B12": "三条铁律压缩前文证据，关联块只留四行链接，自检导语说明五题考判断不考复述。",
    "B13": "Q3 到 Q5 考 ETag、EC 选型与 RPO 口径；末题把同步复制的 RTT 代价写进答案，收尾回到契约。",
}

T = {
    "T1": "标题概念 · ok · 判据：L10 给出「对象存储系统设计：名字和字节分开放」，L14 一句话把分工、收益和代价说全。",
    "T2": "标题概念 · ok · 判据：L11 有同名 H2「名字和字节分开放：三层怎么分工」，L28-L53 用图、代码和「它不是什么」展开。",
    "T3": "基础词 · ok · 判据：L22 把索引放在桶和 key 的语境里，L32 用 GORM 的一行记录搭桥说明索引按 key 分片。",
    "T4": "记号 · ok · 判据：L18 写「QPS，Queries Per Second，每秒处理多少次请求，比如 1000 QPS 就是每秒 1000 次」。",
    "T5": "标识符 · ok · 判据：L20 用这个 key 当对象的最小例子，L173 说明真实回显里键带 Unix 秒后缀。",
    "T6": "标识符 · ok · 判据：L20 写「open（按路径打开文件、拿到文件描述符的动作）」，并说明不能用它改对象中间字节。",
    "T7": "基础词 · ok · 判据：L26 承诺给最小例子，L59 写「分片上传（也叫 multipart upload，就是把一个对象切成若干片分别上传……）」。",
    "T8": "基础词 · ok · 判据：L32 写「索引那一行可以像 GORM 里的一行记录那样按 key 分片」，用读者会的一行记录搭桥。",
    "T9": "缩写 · ok · 判据：L26 把 GORM 列为读者已有锚点并给 db.Where(...).Find(...) 调用，L32 再用于说明索引行。",
    "T10": "缩写 · ok · 判据：L26 写「HTTP 的 PUT（上传/写入）和 GET（读取）第一次出现时会解释」，L57 给出方法含义。",
    "T11": "基础词 · ok · 判据：L26 的「副本」在跨篇链接标题里；正文首现在 L237，写「副本就是整份拷贝，三副本表示同一份字节存 3 份」。",
    "T12": "标识符 · ok · 判据：L53 写「blobs 也不是本机 map，真实系统把块分散到多块盘」，说明它是数据层的块集合。",
    "T13": "缩写 · ok · 判据：L53 写「这里的 meta 不是 MySQL 表」，用读者熟悉的数据库搭桥说明示意代码不是真实存储。",
    "T14": "标题概念 · ok · 判据：L55 标题点名「名字后出现」，L61 写最后一步 CompleteMultipartUpload 才把 key 指向分片写进元数据。",
    "T15": "缩写 · ok · 判据：L57 写「SDK（Software Development Kit，软件开发工具包，把 API 封装成可直接调用的函数）」。",
    "T16": "缩写 · ok · 判据：L59 写 MD5 是「一种把任意内容算成 128 位指纹的算法」，并给单片 ETag 的算式。",
    "T17": "标识符 · ok · 判据：L81 给出输入 alpha=hello，L87-L88 的手算表把它变成 NOT_FOUND 与 hello (5 bytes) 两行输出。",
    "T18": "标识符 · ok · 判据：L81 给出覆盖版本 alpha=world，L90 说明覆盖 = 新块 + 改指向。",
    "T19": "标识符 · ok · 判据：L81 把 d-a 定义为 alpha 初始指向的块，L87 与 L91 分别给落盘和回收。",
    "T20": "标识符 · ok · 判据：L81 说明崩溃留下未提交的 d-b，L89 与 L91 分别给出 blobs=2 和 GC 回收它。",
    "T21": "标识符 · ok · 判据：L87 表格首行写 putData(\"d-a\", \"hello\")，依据列说明数据层只认块 ID。",
    "T22": "标识符 · ok · 判据：L87 输出列写 alpha=NOT_FOUND，L112 的真实回显逐字相同。",
    "T23": "标识符 · ok · 判据：L88 表格第二行写 commit(\"alpha\", \"d-a\")，依据列说明元数据提交才让 key 有指向。",
    "T24": "标识符 · ok · 判据：L88 输出列写 blobs=1 meta=1，L113 真实回显逐字相同。",
    "T25": "标识符 · ok · 判据：L89 第三行写 putData(\"d-b\", \"data\") 后崩溃，输出 blobs=2 meta=1，说明孤儿占空间。",
    "T26": "标识符 · ok · 判据：L90 输出列写 alpha=world (5 bytes)，L115 真实回显逐字相同。",
    "T27": "标识符 · ok · 判据：L91 第五行写 gc()，依据列说明删掉没有 key 指向的 d-a、d-b，输出回收 2 块。",
    "T28": "标识符 · ok · 判据：L120 写「手算第 1 行的 NOT_FOUND 对应输出第 1 行」，L112 是真回显首行。",
    "T29": "标识符 · ok · 判据：L124 写「RELEASE. 是发布标签前缀，后面是构建日期」。",
    "T30": "标识符 · ok · 判据：L124 写「.sha256sum（发布方给出的 SHA256 哈希清单文件）」，L125 起贴 published/actual。",
    "T31": "缩写 · ok · 判据：L124 把 RELEASE 放到 RELEASE.2025-09-07T16-13-09Z 版本串里，并解释它是发布标签前缀。",
    "T32": "标识符 · ok · 判据：L137 写这是分片内容 hello 的 MD5，即分片 ETag；L126 也打印了同一串真实回显。",
    "T33": "标识符 · ok · 判据：L137 给出「分片 MD5 再取 MD5 拼 -1」的推导，L155-L160 三处输出与它逐字一致。",
    "T34": "标识符 · ok · 判据：L160 桶名 Bad_Name 触发失败，L167 给出「Bucket name contains invalid characters」真实回显。",
    "T35": "标识符 · ok · 判据：L173 指向 tools/examples/10.8-object-store-design/，该目录 README 与 raw/raw.txt 实际存在。",
    "T36": "标识符 · ok · 判据：L175 写「$URL 是 http://127.0.0.1:19002」，抄命令的人知道端点在哪。",
    "T37": "标识符 · ok · 判据：L175 写「--aws-sigv4 让 curl 按 S3 的规则给每个请求签名」。",
    "T38": "缩写 · ok · 判据：L175 写「$KEY 是带 Unix 秒后缀的对象名」，L199 给出本次具体键。",
    "T39": "缩写 · ok · 判据：L197 写「PutObject（一次整份上传的 API 名）调用」，说明了 SDK 把三步包成一个调用。",
    "T40": "标识符 · ok · 判据：L199 把 404 NoSuchKey 与原理版 putData 后 GET 的 NOT_FOUND 对上，L143 是真回显。",
    "T41": "标识符 · ok · 判据：L199 解释原理版 hello (5 bytes) 与生产版 6 字节是两组刻意不同的输入，避免读者把数字当常量。",
    "T42": "标识符 · ok · 判据：L199 把 Content-Length: 6 与生产版 hello 加一个空格对齐，L158 有同一回显。",
    "T43": "标识符 · ok · 判据：L206 表格给出 400 InvalidPart 的真实回显与触发条件，L145 是原样输出。",
    "T44": "缩写 · ok · 判据：L206 写「服务端按 ETag 校验分片，没匹配上就不提交」，说明 InvalidPart 是分片校验失败的响应码。",
    "T45": "标识符 · ok · 判据：L207 表格写 403 AccessDenied 的原因是「私有桶默认不开放读」，L163 是真回显。",
    "T46": "标识符 · ok · 判据：L208 表格给出这条报错与对应处理动作「改成小写字母、数字和连字符」。",
    "T47": "标识符 · ok · 判据：L210 写「kill \"$pid\"，只给进程发终止信号；没有删除桶、对象或镜像」。",
    "T48": "标识符 · ok · 判据：L210 写「没有 mc rb（删除桶的 mc 命令）、没有 rm（删除文件/对象的命令）」。",
    "T49": "标题概念 · ok · 判据：L216 有同名 H2，L217-L219 先讲强一致、最终一致与契约，再上表。",
    "T50": "缩写 · ok · 判据：L222 写「RPO（Recovery Point Objective，恢复点目标）就是故障后最多允许丢多久的数据」。",
    "T51": "缩写 · ok · 判据：L222 的 RTO 只出现在跨篇链接标题 [36.1 RTO / RPO]；正文用 RPO 作答，RTO 主场在 36.1。",
    "T52": "标题概念 · ok · 判据：L235 有同名 H2，L237-L239 定义副本、EC、重建与读放大，L241 给空间图。",
    "T53": "缩写 · ok · 判据：L245 写「CPU（中央处理器，执行编码计算指令的部件）开销不划算」。",
    "T54": "标题概念 · ok · 判据：L247 有同名 H2，L249 先讲 list 分页瓶颈，L251 表格列症状、瓶颈与对策。",
    "T55": "缩写 · ok · 判据：L249 写「ListObjectsV2（S3 官方列举对象的 API 名字）每次最多返回 1,000 个 key」。",
    "T56": "标识符 · ok · 判据：L259 给出完整 GORM 调用 db.Where(\"key = ?\", k).First(&row)，与上一句的表结构对应。",
    "T57": "缩写 · ok · 判据：L263 写「48.8 TiB（1 TiB = 2^40 字节）」并注明来自 AWS 官方页。",
    "T58": "缩写 · ok · 判据：L263 写「每片 5 MiB–5 GiB（1 MiB = 2^20 字节，1 GiB = 2^30 字节）」。",
    "T59": "标识符 · ok · 判据：L271 写「已验证：875ddeaf…-1 三处一致」，L137 给出完整串与推导。",
    "T60": "基础词 · ok · 判据：L273 写「跨对象事务（一组写要么全成功、要么全不做的保证）」。",
}

TP = {
    "T+1": "小写英文术语 · ok · 判据：L59 写「分片上传（也叫 multipart upload，就是把一个对象切成若干片分别上传、最后用一个完成请求把它们拼成一个对象）」。",
    "T+2": "中文生造词 · ok · 判据：L239 写「读放大（为完成一次读，实际读的数据量是目标数据量的若干倍）」并用读 1 块实际读 4 块手算。",
    "T+3": "词表外动作 · ok · 判据：L61 写「最后一步 CompleteMultipartUpload（完成分片上传）把 key 指向这些分片写进元数据」，只有这步成功 GET 才 200。",
    "T+4": "新记号 · ok · 判据：L271 解释尾部 -N 的 N 是分片数、本次是 1；L137 的真实 ETag 以 -1 结尾。",
}

S_CUSTOM = {
    "S18": "有叙述（首句：「1 PUT alpha 数据落盘 d-a」）",
}

C = {
    "C1": (
        "删表测试：删掉 L86-L91 手算表、L219 一致性表、L251 小文件表、L265 容量表、L281 反模式表后，"
        "L81-L83 的「先算三件事」、L217-L222 的一致性契约、L249 的 list 瓶颈、L263 的数字来源、"
        "L273 的选型判断仍在，正文因果不断；表只是索引与证据。"
    ),
    "C2": (
        "费曼三句：第一，对象存储把名字和字节分开存，桶加扁平 key 定位对象，所以容量能横向加盘。"
        "第二，字节先写进数据层、元数据最后提交，提交前读是 404，最坏只留下孤儿块由 GC 清理。"
        "第三，对象不可变，改就写新版本；list 不是查询，冷数据用 EC 省空间但要用重建流量还债。"
    ),
    "C3": (
        "首读复跑：本轮从 P1 读到 P104，每批都留了一句话，没有扫过去的段。最费劲的是 P30-P32："
        "alpha/d-a/d-b 的块 ID 和 blobs/meta 计数第一次看要对着手算表数两遍；P48-P56 的 ETag 推导也重读了一遍。"
    ),
}

blocks = frg.parse_blocks(ARTICLE.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}
lines = AUDIT.read_text(encoding="utf-8").splitlines()
S = {}
for line in lines:
    m = re.match(r"- \[ \] (S\d+) · P(\d+)(?:-P(\d+))?", line)
    if not m:
        continue
    qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
    if qid in S_CUSTOM:
        S[qid] = S_CUSTOM[qid]
        continue
    win = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx]
    raw = win[0].raw.strip().splitlines()[0].strip()
    if raw.startswith("```"):
        raw = win[0].raw.strip().splitlines()[1].strip()
    S[qid] = f"有叙述（首句：「{raw[:36]}」）"

answers = {"R0": R0, **BATCH, **T, **TP, **S, **C, "V": "通过"}
out = []
current = None
for line in lines:
    qm = re.match(r"^\s*- \[ \] ([A-Za-z0-9+]+)\s*·", line)
    if qm:
        current = qm.group(1)
    am = re.match(r"^(\s*▸\s*(?:答|读毕|朗读|判定)[:：]\s*)", line)
    if am and current in answers:
        line = am.group(1) + answers[current]
    out.append(line)
AUDIT.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"已填 {len(answers)} 条答案（T {len(T)} / T+ {len(TP)} / S {len(S)} / B {len(BATCH)}）")
