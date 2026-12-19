#!/usr/bin/env python3
"""把 64.8 改造稿的首读答卷填进 exam 工件，题目一字不动。"""
import re
import sys
from pathlib import Path

src = Path(sys.argv[1]); dst = Path(sys.argv[2])
A = {}
A["R0"] = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，"
           "也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

A["B1"] = "标题、一句话、参考，接着开篇故事：周五晚小周给脚本接上大模型，第二周 200 KB 日志撑爆上下文、模型编造特征、`rm -rf` 误删缓存，第三周他承认自己写的是一层运行时 Harness。"
A["B2"] = "只调模型接口解决不了什么；本节三问与不展开的两篇链接；前置知识（Go 基础语法）与示例区入口；策略/运行时/工具三词定义；Harness 标题、顾问比喻、不是什么、十件部件表（索引）引子。"
A["B3"] = "十件部件表；四组归类段、一次完整循环的串讲、为什么不能少；schema 与 PII 解释；while 骨架伪代码；读骨架时先看四条边界。"
A["B4"] = "步数与预算、工具权限、沙箱、终止条件四条边界编号列表；⚠️ 三条警示、🔑 总结；原理版标题与目标；token/预算/compaction/observation 量词与 len/4 近似；先算账引子。"
A["B5"] = "七行手算表（46→144→348→276→289→304→87）；对账句；核心代码三段（tokens、compact、call）与截断说明；跑起来（gofmt/go vet/go run）引子。"
A["B6"] = "原理版真实输出（step1–step5，两次 compact、一次 DENIED、统计行）；对照读数引子与读数表（工具调用/审批拒绝/压缩/步数/最终上下文）。"
A["B7"] = "第 3 步为什么最值得看（拒绝作为 observation）与 🔑；上下文工程标题；上下文工程定义；窗口为什么有上限（链 64.7）；GSSC 四步引子与 Gather/Select/Structure/Compress 逐段讲解。"
A["B8"] = "GSSC 表；XML 与时间衰减解释；轨迹串成链路（链 50.3）；走向图引子与 300 token 走向图；长任务三件套引子与清单；子代理解释；⚠️ 压缩保留清单。"
A["B9"] = "⚠️ 压缩丢信息更贵；工具标题；工具定义与函数调用定义、read_file 调用示例；tool_call→权限门→沙箱图；工具来源引子与四类来源列表；机制表引子与五机制表。"
A["B10"] = "🔑 MVTS；把 CLI 变成工具面标题；kubectl/helm/cobra/cobrax 解释与 84.9 链接；两种执行模型与 flag 解释；子进程/进程内对比表；RunE/Options/FlagSet 解释；怎么选（含限流器解释、重建纪律）；重建命令树。"
A["B11"] = "cobrax factory 代码；server.go:74 注释引子与代码；注册时/运行时各调一次 factory 的说明与并发边界；五个治理点引子与治理表；表内 API 术语解释；cobrax 测试数据（行数、包数、耗时）。"
A["B12"] = "PATH 环境坑与 DefaultEnv；沙箱与安全边界标题；沙箱定义；沙箱不是什么；三岔路口引子与路径图；Clean 归一化说明；resolve() 代码。"
A["B13"] = "六类风险引子与风险表；提示注入/DLP/退避解释；RBAC/ABAC/ReBAC 解释与 38.3 链接；⚠️ 提示注入防线；生产版标题（三条失败路径）；换掉的工具与模型；指名/可抄/可验/可退四词定义。"
A["B14"] = "指名清单（DeepSeek Harness/Claude Code/Codex/MCP/Agent Skills/gVisor/seatbelt/IAM）；SDK v1.9.1 与两个镜像选型；双进程图；服务端 mcp.AddTool 四工具说明；客户端 NewClient/ListTools/权限表/预算/call 说明；可抄与 Docker 定义、run.sh 命令引子。"
A["B15"] = "两条可抄 docker 命令；Dockerfile 十行、环境与 00-env 时间戳；可验引子；生产版 normal 真实输出：init/tools/inputSchema/policy、step1、step2 与 compact 407→276、step3 DENIED、step4 写入 fix_notes.md 通过。"
A["B16"] = "step5 final、统计与 RC=0；ls/cat 回显（115 字节、NOTES-leak.md 不存在）；[init]/schema/notes 三点真跑观察；对拍引子与两版对拍表；差 4 token 的算式；失败路径一引子。"
A["B17"] = "越界回显（../../etc/passwd 与 /etc/passwd 拒绝、docs/../feature_store.md 放行）；归一化后才判的说明；失败路径二引子；schema 三畸形调用回显（缺 path、type 错、limit 超范围）。"
A["B18"] = "两层 schema 校验解释；失败路径三引子（SHELL_TIMEOUT_MS=1000、sleep 5）；超时与正常命令回显；TIMEOUT 作为 observation 说明；工具定义校验引子与 schema 双向校验回显。"
A["B19"] = "schema 校验回显收尾（input_schema→inputSchema 报错）与「字段随协议变」解释；可退引子（READONLY=1）与只读回显 step3–5、统计；审批与只读两道闸门、降级解释；回退手段（savepoint、重放、回滚、指标）与 64.4 链接。"
A["B20"] = "清理引子与 teardown.sh 命令；示例区四个链接；反模式标题、导语与 11 行三列表；最后两条最易低估的反模式提示。"
A["B21"] = "反模式末段；关联标题与 4 行关联（前置/并列/下游/延伸）；自检标题、Q1 与答案、Q2 与答案。"
A["B22"] = "自检 Q3、Q4、Q5、Q6 及各自答案（压缩留什么、子代理、提示注入与 READONLY=1、MCP 与 function calling）。"
A["B23"] = "自检 Q7、Q8 及答案（轨迹字段、重建 cobra 命令树与两步校验取舍），收尾。"

T = {
"T1": "ok · 判据：L245 定义「**工具** 是 Harness 注册给模型的一个函数：名字、参数 schema、执行体、权限标签」，L247 画出 tool_call→权限门→沙箱的量流",
"T2": "ok · 判据：L325 定义「**沙箱**是给工具执行划出的一块受限区域」，L327 说它不是什么，L331 给路径三岔口图，L341 给 resolve() 代码",
"T3": "ok · 判据：L15「137 行的 Go 原理版」与 L110「完整程序 137 行」指明「行」是代码按行计数的普通词",
"T4": "ok · 判据：L23 已补「`rm -rf` 是递归、强制、不加确认的删除命令」，故事里说明它顺手删了别人的缓存",
"T5": "ok · 判据：L29 写「向量检索（RAG）的算法细节」并链到 64.6，说明 RAG 即向量检索",
"T6": "ok · 判据：L31 只要求 Go 基础语法（`struct`、切片、`map`、`interface`），读者画像会 Go 基本语法",
"T7": "ok · 判据：L35 标题；L41 十件部件表；L79–L84 四条边界编号列表；L68 while 骨架承接",
"T8": "ok · 判据：L64 用「`path` 必须是字符串、必填」举例 schema，L421 的 inputSchema 里 path 是 required 字段",
"T9": "ok · 判据：L94「4 个英文字符算 1 个 token（`len/4` 整除）」，L113 代码注释再次点明",
"T10": "ok · 判据：L94 解释 compaction（超预算压成摘要），L120 函数注释「超预算：只留 system + summary + 最近结果」，L150 讲截断",
"T11": "ok · 判据：L152 说明它是实跑所用镜像，L386 标「编译镜像 `golang:1.27.1-bookworm`」，L399 解释镜像是什么",
"T12": "ok · 判据：L144 代码返回 `DENIED: ... requires human approval`，L193 表说明没审批直接 DENIED、模型收到可读拒绝，L198 解释拒绝作为 observation",
"T13": "ok · 判据：L202 标题；L204 定义上下文工程管「这一轮能看到的全部文本怎么拼、拼多少、放不下丢什么」，L225 给走向图",
"T14": "ok · 判据：L206「Transformer」一词的子串误命中，正文没有把 ns 当记号；L206 本身在讲上下文越长算力和延迟越高",
"T15": "ok · 判据：L219 解释「XML 是一种用 `<tag>...</tag>` 包住内容的文本格式，这里就是拿标签把指令和数据隔开」",
"T16": "ok · 判据：L245 举例模型输出「我要调用 `read_file`，参数是 `{\"path\":\"feature_store.md\"}`」这种结构化调用",
"T17": "ok · 判据：L274 说明 cobrax 遍历 cobra 命令树、生成参数 JSON Schema、注册成 MCP 工具，把命令行工具变成模型可调用的工具面；L276 讲两种执行模型",
"T18": "ok · 判据：L274「`helm`（打包和部署 Kubernetes 应用的工具）」",
"T19": "ok · 判据：L283「`RunE` 是 cobra 里「真正执行这条命令的那个函数字段」」，L281 表也按 RunE 闭包描述进程内模型",
"T20": "ok · 判据：L283「`FlagSet` 是 cobra 存放命令行参数（flag）的集合」",
"T21": "ok · 判据：L285 已补「限流器（限制单位时间请求数的组件）」，与数据库连接、缓存客户端并列为进程内模型的复用对象",
"T22": "ok · 判据：L311 表把 `AllowCmds` 列在命令白名单行，L317 解释 `AllowCmdsContaining` 与 `ExcludeCmds` 的白/黑名单语义",
"T23": "ok · 判据：L311 表「默认全暴露会把 `delete`、`exec` 一起交给模型」，L597 反模式再举 `delete` 被交出去的风险",
"T24": "ok · 判据：L317「`AllowCmdsContaining` 是「命令名里含某个子串就放行」的白名单」",
"T25": "ok · 判据：L317「`NoFlags` 是「一个参数都不暴露」」",
"T26": "ok · 判据：L313 表自动排除「没有 `Run` 的命令」，L283 解释 RunE 是 cobra 命令的执行函数字段，没有它命令不执行",
"T27": "ok · 判据：L317 解释 readOnlyHint/destructiveHint/idempotentHint 是 MCP 协议里工具注解的三个布尔字段、「只是提示、不是强制」",
"T28": "ok · 判据：L321 说 macOS 子进程常见的 PATH 只有这四个目录，并解释 PATH 是装满可执行程序目录的环境变量",
"T29": "ok · 判据：L321「在 `enable` 时把当前 PATH 写进编辑器配置（cobrax 的 `DefaultEnv` 就是干这个的）」",
"T30": "ok · 判据：L325 沙箱定义、L327 不是什么、L331 图、L341 resolve() 代码、L363 风险表、L376 总结硬边界",
"T31": "ok · 判据：L365 表用「网页或文件里写…」举例，L372 解释提示注入是把指令藏在网页、文件、工具返回里——普通词「页」",
"T32": "ok · 判据：L374 展开「RBAC（Role-Based Access Control，基于角色的访问控制：先给角色授权，再把人挂到角色上）」",
"T33": "ok · 判据：L380 说明原理版工具是内存函数，放到真实系统里工具变成另一进程上的服务、通信走真实协议，L388 给双进程图",
"T34": "ok · 判据：L382 把「可退」定义为回滚、降级或只读的开关，L573 补「**回滚**（把正在跑的版本切回上一个可用版本）」",
"T35": "ok · 判据：L395「用 `mcp.AddTool` 注册四个工具」，L515「`mcp.AddTool` 按结构体自动校验 `arguments`」，L634 说明它把结构体生成 inputSchema",
"T36": "ok · 判据：L395 已补「`.txt` 是只含字符的纯文本」，与 `.md` 并列为 search_docs 的搜索范围",
"T37": "ok · 判据：L395 已补「`sh -c` 表示把后面一串字符交给系统 shell 执行」",
"T38": "ok · 判据：L395「参数结构体上的 `jsonschema` 注释被 SDK 自动转成了每个工具的 `inputSchema`（输入参数 schema）」",
"T39": "ok · 判据：L397「用 `mcp.NewClient` 连上 server 并 `ListTools` 拿工具清单」",
"T40": "ok · 判据：L397「关键差别在 `call`：它先过本地权限门，再走真实 `sess.CallTool`」，上文说客户端做四件事之一就是封装调用",
"T41": "ok · 判据：L397「服务端返回 `IsError` 时把文本包成 `TOOL_ERROR: ...` 返回给模型」，L479 的真实回显就是此形态",
"T42": "ok · 判据：L397「用 `mcp.NewClient` 连上 server 并 `ListTools` 拿工具清单」，L420 `[tools]` 行就是它的返回",
"T43": "ok · 判据：L399 已补「镜像（image）是打包好的只读文件系统快照，容器是按镜像启动的进程」",
"T44": "ok · 判据：L412 把 `go mod download` 列为 Dockerfile 一步（下载 Go 依赖），L386 说 `go.mod` 写 `go 1.25.0`",
"T45": "ok · 判据：L412「编出 `/app/mcp-server` 和 `/app/harness` 两个二进制」，L409 用 `/app/harness -case normal` 运行",
"T46": "ok · 判据：L412「`raw/00-env.txt` 里记着时间戳 `2026-12-18T00:21:53Z`」，指示例区 raw 目录里的环境回显",
"T47": "ok · 判据：L460「`[init]` 打印的 `protocol=2026-07-28` 是 SDK 客户端和服务端协商出来的 MCP 协议版本」",
"T48": "ok · 判据：L460「`read_file inputSchema` 是 SDK 从 Go 结构体生成的——注意它没有 `minimum`/`maximum`」",
"T49": "ok · 判据：L460「`jsonschema` 标签里的说明文字只变成了 `description`」",
"T50": "ok · 判据：L438/L453/L460 说明 `fix_notes.md` 是审批通过后写入的 115 字节笔记文件，`NOTES-leak.md` 未落盘",
"T51": "ok · 判据：L475「同一镜像加 `-case sandbox`，连发三个 `read_file`」，配 L477 起的真实越界回显",
"T52": "ok · 判据：L421 inputSchema 的 description 写明 limit 范围 1-2000，L496 说明第三例是 `limit` 超出范围，L508 handler 报 `limit must be between 1 and 2000`",
"T53": "ok · 判据：L517 已补「`sleep 5`（让进程睡 5 秒的命令）」，L522 回显 TIMEOUT 被杀",
"T54": "ok · 判据：L533 已补「`context.WithTimeout`（Go 标准库里给一段操作设截止时间、到点自动取消的机制）」",
"T55": "ok · 判据：L535「手写的一份 MCP `Tool` 对象」，L550「MCP 的 `Tool` 只 `required: [name, inputSchema]`」",
"T56": "ok · 判据：L535 已补「MCP 官方仓库里 2025-06-18 版本的协议 schema 文件 `schema/2025-06-18/schema.json`」",
"T57": "ok · 判据：L552「把 server 拧成只读：加环境变量 `READONLY=1` 重跑同一组正常动作」，L560 回显 server 侧拒绝写",
"T58": "ok · 判据：L575「用同目录的 `teardown.sh` 删掉本轮创建的镜像、临时工作目录和调试期留下的 Go 缓存卷，并打印残留检查」",
"T59": "ok · 判据：L312 表列 `ExcludeFlags(\"token\", \"secret\")` 过滤带凭据的 flag，L276 定义 flag，L597 反模式给出 `ExcludeFlags(\"token\")` 的解决之道",
"T60": "ok · 判据：L560 真实回显 `TOOL_ERROR: DENIED: server is read-only (READONLY=1); write_note is disabled`，L618 解释生产版只读模式下的这个形态",
}
TP = {
"T+1": "小写英文「compaction」 · P32 L94 · ok · 判据：L94 给「**compaction**（压缩）：把历史消息压成一条摘要，只留系统提示、摘要和最近一条工具结果」，L48 表也写「压缩（compaction）」",
"T+2": "中文术语「轨迹」 · P19 L58 · ok · 判据：L53 表列「轨迹/遥测：每步的模型输出、工具调用、token、耗时」，L58 说明每一步都记进轨迹供复盘和评测",
"T+3": "小写英文「flag」 · P77 L276 · ok · 判据：L276 给「**flag**（命令行参数，比如 `--namespace prod`）」，L283 再说并发调用会串 flag",
}
S = {
"S1": "有叙述（首句：「周五晚上九点，做推荐系统的后端工程师小周把一段脚本接上了大模型：」）",
"S2": "有叙述（首句：「模型是策略，Harness 是运行时」）",
"S3": "有叙述（首句：「周五晚上九点，做推荐系统的后端工程师小周把一段脚本接上了大模型：」）",
"S4": "有叙述（首句：「把模型想成一位能力很强、但第一天上班、没有工牌的顾问」）",
"S5": "有叙述（首句：「原理版的目标只有一个：不装数据库、不连网络」）",
"S6": "有叙述（首句：「原理版里你看到了压缩的动作」）",
"S7": "有叙述（首句：「上下文决定模型」）",
"S8": "有叙述（首句：「企业里大量能力本来就不是 HTTP 服务」）",
"S9": "有叙述（首句：「前面的工具、审批、压缩都在回答」）",
"S10": "有叙述（首句：「原理版里的工具是内存函数」）",
"S11": "有叙述（首句：「下面这些坑，每一条都在真实项目里见过」）",
"S12": "有叙述（首句：「前置：[64.6 向量检索与 RAG]」）",
"S13": "有叙述（首句：「Q1 Harness 与模型 API 的区别是什么」）",
"S14": "有叙述（首句：「服务端 [prod/cmd/server/main.go]」）",
"S15": "有叙述（首句：「Q8 进程内模型为什么要求」）",
"S16": "有叙述（首句：「把这些来源放在一起看」）",
"S17": "有叙述（首句：「RunE 是 cobra 里」）",
}
A["C1"] = ("删表测试通过：删掉 L43、L98、L190、L212、L262、L278、L309、L363、L464 九张表后正文仍讲得通——"
          "L56 四组归类段把十件部件串成循环，L108 对账句接住手算表，L208-L210 与 L219 自己把 GSSC 与 XML 讲完，L276 与 L280-L287 把两种执行模型和重建讲完，L325-L341 定义沙箱并配图和代码；"
          "最明显受影响的只有 L43 十件部件表和 L464 两版对拍表，删掉后少的是逐行对照索引，不是理解链路。")
A["C2"] = ("Harness 是包在模型外面的一层运行时，把一次模型调用变成能循环、能审批、能压缩上下文、能查轨迹的流程；"
          "工具只给最小可行集并过权限门，危险拒绝和信息错误都作为 observation 回给模型而不是把程序打崩；"
          "安全兜底靠沙箱硬边界和只读开关，不靠提示词。")
A["C3"] = ("这轮从 P1 读到 P181 全部读过；最慢的是 L112-L148 的三段 Go 代码（要对照 L94 的 len/4 与加 4 头开销逐位手算）和 L395-L412 的生产版说明（新增的 Docker、sh -c、CGO_ENABLED 解释都要停下来核对），其余段落一遍读通。")
A["V"] = ("通过：第一屏有具体的人、场景和麻烦（小周与误删事故）且三个核心词先给定义；标题三个概念「工具」「上下文」「沙箱」都有同名节且配图/代码，check-coverage 三概念全 OK；"
        "术语在首现处有全称与白话（Harness、MCP、schema、PII、token、compaction、GSSC、XML、MVTS、DLP、RBAC/ABAC/ReBAC、IAM、Docker、stdio、inputSchema 等），"
        "抽查 60 题与三道补题全部 ok 并指到行号；两层演示齐备：原理版 137 行 Go 有七行手算表与真实输出逐位对上，生产版用真实 MCP Server 有可抄命令、可验回显、三条失败路径与 READONLY=1 可退开关；"
        "反模式 11 行三列，关联块 4 行在自检之前，自检 8 题在 3–5 题区间上限内，示例区 README 与 raw 回显齐全，check-readability 0 提示、check-depth 通过。")

lines = src.read_text(encoding="utf-8").splitlines()
out=[]; cur=None
for line in lines:
    m = re.match(r"^-\s*\[ \]\s*([A-Z]\+?\d*)\s*·", line)
    if m: cur = m.group(1)
    if line.lstrip().startswith("▸") and cur:
        prefix = line.split("：")[0] + "："
        val = A.get(cur) if cur in A else (T.get(cur) if cur in T else (TP.get(cur) if cur in TP else S.get(cur)))
        if val is None: raise SystemExit("missing answer for "+cur)
        out.append(prefix + val); continue
    out.append(line)
dst.write_text("\n".join(out)+"\n", encoding="utf-8")
print("written", dst)
