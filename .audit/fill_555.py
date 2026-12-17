#!/usr/bin/env python3
"""Fill the T0 first-read audit worksheet for 55.5 after `first-read-gate.py exam`."""
from pathlib import Path

P = Path(".audit/55.5-向后兼容-首读-2026-12-17.md")
lines = P.read_text().splitlines()

T = {
1: "ok · 判据：L23 写了「这种旧版本的使用者不改一行代码，也能继续正确工作的性质，就是向后兼容」。",
2: "ok · 判据：L79-L83 用「安全 / 警告 / 破坏」逐条分类并给出检查单。",
3: "ok · 判据：L15 的「一行代码」就是字面意思，不是术语；整句强调旧消费者不用改代码。",
4: "ok · 判据：L19-L21 写了小周的发布和接入方挂掉的完整场景。",
5: "ok · 判据：L19 写了 int64 是「范围更大的 64 位整数」，并给了 amount 从 int32 换过去的例子。",
6: "ok · 判据：L19 写了「新状态 refunded（已退款）」。",
7: "ok · 判据：L21 写了 JSON 是 `{\"key\": value}` 文本格式，key 就是花括号里的字段名。",
8: "ok · 判据：L27 把 GORM 当作读者已会的锚点，并给出 `db.Where(\"id = ?\", 1).First(&order)` 例子。",
9: "ok · 判据：L31-L37 逐段对齐方向、契约、字段号与工具，L41 小表可回查。",
10: "ok · 判据：L31 写了 schema registry 的 BACKWARD 指「新消费者读旧事件」，并提醒与接口语境相反。",
11: "ok · 判据：L35 写了「Protobuf 是写消息字段清单的语言，`.proto` 文件编译后生成 Go 解析代码」。",
12: "ok · 判据：L37 写了「`buf` 是比较两份 `.proto` 定义有没有破坏性改动的命令行工具」。",
13: "ok · 判据：L37 写了 Sunset 是 RFC 8594 定义的响应头，用来给计划下线时间。",
14: "ok · 判据：L44 的向前兼容例子写了 v2 客户端读到 v1 没有的 coupon 时用默认值。",
15: "ok · 判据：L46 用 `string id = 1;` 举例，说明字段号就是字段的二进制身份证。",
16: "ok · 判据：L53 写了 openapi-diff 加 `--fail-on-incompatible` 会让破坏性变更返回非零退出码。",
17: "ok · 判据：L55 写了 Thrift 是另一种接口定义语言，并对应 `.thrift` 文件。",
18: "ok · 判据：L77 与 L290 说明退出码 0 表示通过、100 是 buf 判破坏的专用码、非零拦发布。",
19: "ok · 判据：L375 写了 FORWARD 管「旧消费者读新事件」，与 BACKWARD 方向相对。",
20: "ok · 判据：L59 写了 SDK 是「给外部接入方集成用的开发包」。",
21: "ok · 判据：L75 举了 `amount_cents` 作为把单位写进字段名的例子。",
22: "ok · 判据：L79-L81 写了判据与安全一侧的具体情形，L97 表给出速查判定。",
23: "ok · 判据：L81 写了枚举增加新值时旧消费者的 switch 必须能走 default；switch 属于 Go 基础语法。",
24: "ok · 判据：L83 写了改类型 `int32 → int64` 属于破坏，并说明旧解析器会失败或截断。",
25: "ok · 判据：L95 写了这张表是「评审时的手边索引」，即快速查阅入口。",
26: "ok · 判据：L107 写了新增必填带默认值要让工具报 WARN 并进人工评审。",
27: "ok · 判据：L107 把 WARN 与人工评审绑定，L79 也把「警告」列为三类判词之一。",
28: "ok · 判据：L113 写了「复制出去 `go run main.go` 就能跑」，给了入口命令。",
29: "ok · 判据：L168 写了 semantic 字段例如 `\"yuan\"` / `\"cents\"`，代表金额单位。",
30: "ok · 判据：L170 写了 report 按 `BREAKING → WARN → OK` 严重程度排序打印。",
31: "ok · 判据：L170 写了出现任何 BREAKING 时返回 false，对应退出码 1。",
32: "ok · 判据：L170 定义了结论判词，L190 的例子显示零 BREAKING 时结论是 COMPATIBLE。",
33: "ok · 判据：L172 写了接进 CI 时用 `go run main.go || exit 1`，退出码非零即拦截。",
34: "ok · 判据：L204 写了场景①的 channel 是警告，L119 也写了 channel 是带默认 web 的必填字段。",
35: "ok · 判据：L206 写了发现 BREAKING 后调用 `os.Exit(1)`，所以退出码是 1。",
36: "ok · 判据：L234 与 L254 写了弃用要给时间表（内部 2–4 周、移动端 12–24 个月等），不能突然删。",
37: "ok · 判据：L258 写了把检查拆到三个契约面并在 CI 拦破坏，L262 说明三道门如何拦。",
38: "ok · 判据：L258 列出了 raw/02、raw/03、raw/04 三份完整原始输出文件。",
39: "ok · 判据：L260 写了事件 schema 用 `apicurio/apicurio-registry:3.3.7` 的 Confluent 兼容 API。",
40: "ok · 判据：L262 写了 proto/old 与 openapi/old.yaml 是示例固定的旧契约基线。",
41: "ok · 判据：L262 写了 `$PWD` 是当前目录，并解释挂载到容器 /work 的含义。",
42: "ok · 判据：L264 写了 proto/safe 只加一个可选字段 `coupon = 4`。",
43: "ok · 判据：L278 写了回显对应 `buf_safe_exit=0` 与 `buf_new_exit=100`。",
44: "ok · 判据：L292 写了 `order.proto:5:1` 指向 status 被删除的位置。",
45: "ok · 判据：L292 写了 CI 里用 `docker run ... || exit 1` 把非零退出码统一成拦住。",
46: "ok · 判据：L292 写了 buf.yaml 的 `breaking.use: [FILE]` 表示按文件级规则比较两份定义。",
47: "ok · 判据：L292 写了 FILE 是文件级规则，并解释了它的含义。",
48: "ok · 判据：L294 写了 openapi/safe.yaml 只给响应加一个可选字段 request_id。",
49: "ok · 判据：L294 写了响应里 amount 的类型从 integer 改成 string，integer 即整数类型。",
50: "ok · 判据：L333 写了 safe 一栏工具判定响应 schema 是 Backward compatible，退出码 0。",
51: "ok · 判据：L335 列出 currency 字段，L375 解释了把 currency 改名成 curr 导致 409。",
52: "ok · 判据：L375 写了 config_http=200 把兼容模式设成 BACKWARD。",
53: "ok · 判据：L375 写了 v2breaking_http=409 拒绝改名后的 schema，并指出 `curr at /fields/2`。",
54: "ok · 判据：L375 写了 v2fixed_http=200 返回 id 3，兼容模式仍是 BACKWARD。",
55: "ok · 判据：L379 写了把 proto/old/order.proto 覆盖回 proto/new/order.proto 后重跑得 `buf_rollback_exit=0`。",
56: "ok · 判据：L379 写了确实要改结构时发新消息类型 OrderEventV2，旧类型保留到消费者迁完。",
57: "ok · 判据：L380 写了用 openapi/rollback.yaml 重跑实测 `oas_rollback_exit=0`。",
58: "ok · 判据：L398 写了 ci-check.sh 把三道门串起来，任一步不符合预期就置 fail=1。",
59: "ok · 判据：L398 写了完整原始输出在 raw/06-remote-docker-ci-check.txt，L400 给出关键回显。",
60: "ok · 判据：L416 写了三条边界，并说明验证后已清理容器与临时目录、只保留本地 raw/ 回显。",
}
B = {
"B1": "小周周五发布后接入方挂掉的场景、本节范围与读者前置知识。",
"B2": "把方向、契约、schema、字段号、语义、工具与窗口几个词一次性对齐。",
"B3": "六个契约面逐面说明契约内容、检查手段与链接，并给出六道门总览。",
"B4": "工具只拦结构拦不住语义，以及变更分类的判据、安全/警告/破坏三档与误判点。",
"B5": "原理版分类器的输入手算、compare 核心代码与 report 收尾逻辑。",
"B6": "分类器远程真实输出逐场景解读，以及退出码与手算一致的意义。",
"B7": "兼容窗口为什么至少 N-1、要落到契约测试、窗口终点与唯一例外。",
"B8": "弃用六步流程、双信号响应头、消费者分类时间表与经验区间。",
"B9": "生产版三道门选型与镜像版本，Protobuf 用 buf 的命令与真实回显。",
"B10": "buf 退出码与回显读法、OpenAPI 用 openapi-diff 的命令与回显。",
"B11": "openapi-diff 回显读法，事件 schema 用 registry 注册 v1/v2 的命令。",
"B12": "registry 的 200/409/200 回显、兼容模式方向与三条失败路径的可退动作。",
"B13": "可退动作真实回显、ci-check.sh 串起三道门与 CI_FAIL=1 的含义。",
"B14": "生产版三条边界代价，以及反模式的三类错法与速查表、收尾建议。",
"B15": "关联篇目清单，以及六道自检题的判断与答案。",
}
S = {
"S1": "有叙述（首句：「周五下午 4:20，订单服务的小周刚发完一个「很小」的版本。」）",
"S2": "有叙述（首句：「兼容不是「我改了但你应该还能跑」，而是旧消费者不改一行代码也能继续正确工作」）",
"S3": "有叙述（首句：「周五下午 4:20，订单服务的小周刚发完一个「很小」的版本。」）",
"S4": "有叙述（首句：「先花一分钟把几个词对齐。」）",
"S5": "有叙述（首句：「小周那次只盯着 .proto 看了一眼，觉得「没删字段就没事」。」）",
"S6": "有叙述（首句：「现在回到小周那份发布单，逐项判。」）",
"S7": "有叙述（首句：「工具各管一面，日常评审却需要一句统一的判词」）",
"S8": "有叙述（首句：「分类器告诉你「这次改动会不会破坏」，接下来要回答「旧版本要留多久」。」）",
"S9": "有叙述（首句：「兼容的另一半是体面下线。」）",
"S10": "有叙述（首句：「原理版回答了「怎么判」，生产上还要回答「谁在每次提交时替你判」。」）",
"S11": "有叙述（首句：「前面几节都在讲该怎么做，这里把最常见的错法集中列出。」）",
"S12": "有叙述（首句：「前面几个小节提到版本号、契约测试、数据库迁移和回滚」）",
"S13": "有叙述（首句：「Q1 小周这次改动」）",
"S14": "有叙述（首句：「这里的 100 不是崩溃，是 buf breaking 判出破坏性变更的专用退出码」）",
"S15": "有叙述（首句：「Q6 弃用一个接口，最少做哪四件事？」）",
"S16": "有叙述（首句：「这里有两个容易误判的点，值得单独说。」）",
"S17": "有叙述（首句：「先手算一遍再看代码。」）",
}
TP = {
"T+1": "ok · 判据：L335 写了 subject 是「注册中心里一组 schema 的名字」，属于小写英文术语。",
"T+2": "ok · 判据：L51 写了「所谓契约面，就是一份对外承诺所在的位置」，属于中文生造词。",
"T+3": "ok · 判据：L83 写了收紧校验就是「原来可空、现在必填」，属于动作。",
"T+4": "ok · 判据：L37 写了「N-1 指当前版本的前一版」，属于记号。",
}

cur = None
out = []
for line in lines:
    if line.startswith("- [ ] "):
        cur = line[6:].split(" ", 1)[0]
    if line.strip() == "▸ 答：":
        val = None
        if cur == "R0":
            val = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
        elif cur.startswith("T") and cur[1:].isdigit():
            val = T[int(cur[1:])]
        elif cur in TP:
            val = TP[cur]
        elif cur == "C1":
            val = "删了词对齐小表（L41）、变更分类速查表（L97）、兼容窗口表（L212）、反模式表（L426）四张表。L31-L37、L81-L83、L210、L420-L424 的段落仍把方向、分类、窗口和常见错法讲通，没有读断；表只承担速查索引。"
        elif cur == "C2":
            val = "兼容就是旧消费者不改代码还能读懂新数据。改动按删除/改类型/改语义/收紧必填判破坏，按枚举加值和默认值变化判警告，靠 buf、openapi-diff 与 schema registry 在 CI 拦结构破坏。工具拦不住语义，N-1 窗口与弃用时间表必须靠契约测试和调用量观测补齐。"
        elif cur == "C3":
            val = "本轮从第 1 段读到第 121 段，没有跳段；最费劲的是登记 registry 那段命令与 409 回显（L346-L375），需要对照 v1/v2safe/v2breaking/v2fixed 四个 schema 才把方向和失败点对上。"
        if val is not None:
            line = "  ▸ 答：" + val
    elif line.strip() == "▸ 读毕：" and cur in B:
        line = "  ▸ 读毕：" + B[cur]
    elif line.strip() == "▸ 朗读：" and cur in S:
        line = "  ▸ 朗读：" + S[cur]
    elif line.strip() == "▸ 判定：" and cur == "V":
        line = "  ▸ 判定：通过"
    out.append(line)

P.write_text("\n".join(out) + "\n")
print("filled", len(out), "lines")