# 项目长期记忆（luban 书稿）

## 结构

- 正文：`v2/L<层>-<类>/<章号>-<章名>/<节号>-<节名>.md`；每节开头是 HTML 注释头（作者/时间/路径），然后是 `# 节号 标题`、`## 一句话`。
- 写作规范：`~/.workbuddy/skills/luban-writing/`（T0 初学者可读性 + 两层演示 + 类型门槛 + 脚本）。
- 审查：`审计报告/41-50-生产级代码与案例审查-2026-12.md`（表格：文章 / BUG 编号 / 判定 / 生产级代码 / 真实案例 / 主要缺口），单篇改造记录放同目录 `47.x-…-审阅与改造-2026-12.md`。
- 示例区：`tools/examples/<节号>-<主题>/`（`README.md` + 可跑脚本 + 配置 + 输出留存）。

## 约定（用户明确要求，必须遵守）

1. **通过的文章正文不留任何状态标签**：不写 BUG 头、不写「✅ 修复记录」、不写「复核记录 / 判定通过」。判定只写在审查报告的表格行（`✅ 通过（YYYY-MM-DD 复测）`）和「复核」段里。48.2 / 48.5 / 48.6 / 47.1 已是这个样式。
2. 文章正文不出现「本文」「这一讲」「众所周知」等自指与草稿口吻。
3. 实测数字必须能复跑：正文指向 `tools/examples/<dir>/`，命令贴真实回显；跑不了的（如 K8s 清单）标「未验证 + 缺什么条件」，不冒充实测。
4. **判 T0 通过必须过首读闸门**（2026-12-12 用户明确要求）：审阅时跑 `python3 ~/.workbuddy/skills/luban-writing/scripts/first-read-gate.py exam <节.md>` → 逐项填「▸ 答：」→ `verify <节.md> --audit <工件>`，**退出码 0 才能写通过**（2 = 合法打回，1 = 没审）。不许用 `check-readability` / `check-coverage` 全绿、自己填空的卡点表、自己挑的「随机三段」代替首读；**脚本扫出的候选不是术语全集**——小写英文、中文生造词、词表外动作、新记号四类它扫不到，工件第 2b 步必须补 ≥3 条，只答脚本给的题判卷直接不合格；稿改过要重新出题重读（工件带 `source-sha1`）。42.3 第二轮判通过就是这么放水的，已撤销。

## 全书读者画像（用户 2026-12-11 明确要求，提到全文层级；每一章、每一节都按这个人写）

- **画像**：Go **初级**工程师；会 Go 基本语法；**只会一点 GORM**（会写 `db.Where(...).Find(...)` 这种调用）；**从没亲手写过 SQL**；**也没用过 Redis、Kafka、RPC 框架**等各类中间件与组件。
- **推论**：① 没亲手用过的一律按「第一次见」处理——SQL（`SELECT`/`JOIN`/`GROUP BY`/索引/`EXPLAIN`/事务语句）、Redis、Kafka、RPC、消息队列、注册中心、网关……都不能假设"写过 SQL 就懂"；名词首次出现处必须解释（先说是什么、解决什么问题，再展开）。② 读者唯一的锚点是 GORM 调用和 Go 语法：能搭桥就并排给出「这条 SQL ⇄ 等价的 GORM 写法」；主库/从库、行/列/页、key/value 这类"太常见"的词也不能跳过定义。③ 画像只规定起点不规定终点：生产级代码、真实配置与输出、失败路径一条不减，只是每引入一个新组件多铺一级台阶（是什么 → 不用它会怎样 → 最小可跑示例 → 真实用法）。
- **落地位置**：已同步写进写作规范 `~/.workbuddy/skills/luban-writing/` 的 0.1 读者画像（源文件 `src/sections/00-头部.md`，已重新生成 `SKILL.md`；改前备份为 `*.bak-2026-12-11`）。
- **可读性必须验证**：每节写完/改完都按这位读者做首读模拟，逐段查陌生词与卡点，登记并修掉后才判通过；按**首现行**核对术语；"太常见"的基础词最易漏；首读至少两遍。**首读按 0.4 协议走 `first-read-gate.py`（exam → 作答 → verify），不接受自证**（见「约定」第 4 条）。

## 第 44 章 数据库：额外要求（在全书画像之上）

- 第 44 章是全书重点章，必须非常认真地写，标准高于其他章，不能套模板草率带过；名词解释与首读验证在这一章执行得最严。

## 全书口径（改一次、别处别再写反）

- **缓存 TTL 与复制延迟**：TTL 决定"被固化的旧值能活多久"，不决定"旧值会不会出现"；回填源是从库时，拉大 TTL 只会让旧读比例上升（46.3 实测 53% → 89%），修法是回填读主库。"T 要远大于主库延迟"说的是**延迟双删的第二次删除**，不是缓存 TTL。
- **一致性分级 vs 一致性模型**：第 16 章（线性/顺序/因果/最终 + 会话保证）是约束强度轴、是词汇表；46.3 是陈旧时长轴、是定价与预算；18.4 提供"读到旧值的概率"这类测量口径。三处引用时别把谱系图当分级表。
- **Hash Tag 的口径（41.6 已写死，41.11 一致，别写反）**：花括号是**把一组 key 聚到同一个槽**的工具（服务于 MGET/事务/Lua 的同槽要求），不是打散热点的手段；拆热点 key 用**不带花括号的后缀**让每个 key 独立哈希（41.6 实测：无花括号 16 片 5/6/5，`{product:42}:rN` 与 `product:{42}:rN` 两种写法都 16 key 全落 1 槽）。用 Hash Tag 换批量便利就要接受该实例成新热点。

- **紧凑编码的口径（41.12 实测写死，别处别写反）**：① **listpack 不比 ziplist 省字节**——内容 240 B 的项 ziplist 243 / listpack 244（`backlen` 到 128 B 以上变 2 字节，`prevlen` 仍 1 字节），5000 项 listpack 多 0.4%；内容 >4 KB 时 listpack 头 5 字节 vs ziplist 2 字节（差 +4）。它省的是「依赖关系」不是字节。② 连锁更新时每项都**定格在 254**（`prevlen` 换成 5 字节后不再变），不是 258/262。③ 连锁条件只与「原有元素离 253 多近」有关：240/247 只改 1 项，250/253 改全表（Redis 3.0.7 实测 0.7 ms vs 1257.3 ms）。④ hash 编码单向不可逆：513 字段删回 5 字段仍 hashtable（9735 B vs 新建 386 B），只能重建 key。

## 环境坑（踩过的）

- Docker Desktop 用 `-v 单文件:/etc/nginx/nginx.conf` 挂载时，宿主改文件后容器可能读到半截内容（`nginx -t` 报 unexpected EOF）→ **挂整个目录**。
- Docker Redis Cluster（41.6 实测）：宿主 7000 被 AirPlay 占用 → 容器内统一 7000 靠 IP 区分；bridge 网络 announce 127.0.0.1 会卡死 gossip（容器内 loopback 不是宿主）→ announce 固定容器 IP（如 172.30.0.10-15），cluster create 与 Go 客户端都进网络内容器跑（宿主机连不到容器内网）；`CLUSTER NODES` 副本行只有 8 字段（无槽位段），解析判据 `len(f)>3`。
- 不要 `pkill -f backend`：会匹配到 Docker Desktop 的 `com.docker.backend`，把守护进程打掉。
- 本机 curl 一律加 `--noproxy '*'`，否则会走代理隧道。
- bash 3.2（macOS 自带）：`$var，` 里中文全角逗号会被当成变量名的一部分 → 用 `${var}`。
- Debezium/Kafka Connect：关 schema 信封要在 **connector JSON** 里写 `value.converter.schemas.enable=false`（worker 级 env `KEY_CONVERTER_SCHEMAS_ENABLE` 不生效）；`PUT /connectors/{name}/offsets` 是 405，写位点要直写 `connect_offsets` topic（指已删文件才稳定 1236，指中间文件会意外恢复）；`DELETE .../offsets` 必须先 stop；数消息用 `kafka-get-offsets.sh`，console consumer 的 `--timeout-ms` 不可靠。
- dbt 1.12+：schema.yml 用 `data_tests:` 替代旧 `tests:`；`set -euo pipefail` 的演示脚本里，预期失败的 `dbt test` 要 `|| true`。
- luban-writing 脚本：check-coverage 的"节"到**第一个三级标题**为止——给标题概念补代码要放在 H2 直属段落；`check-examples.py` 要从仓库根跑。
- franz-go `PollFetches` 空轮询永不返回（`source.go` 只在含数据/错误时唤醒 poller）：「没新消息就退出」必须给每次 poll 挂超时 context；FetchMaxWait 只管 broker 侧长轮询时长。死信 topic 必须先建，否则写死信报 UNKNOWN_TOPIC_OR_PARTITION 且 producer 静默内部重试，消费者表象卡死。
- Kafka 实验间要 `redis-cli flushdb`：dedupe:* 键 TTL 24h 残留会污染后续去重实验。
- 写作教训（46.8/46.7 两次踩中）：生词最易漏定义的位置是开篇「不解决的问题」段和"太常见"的基础词（主库/从库级）；首读模拟至少两遍，改造本身会引入新卡点。
- 过期字典开销口径（41.5/41.9）：41.5 实测约 **30 B/条**（12 万条 +3.64 MB），41.9 测得约 36 B/条——同一量级，差别来自哈希表扩容时机摊销；两处都别改反，正文写「30–36 字节/条」即可。
- Redis 演示坑：LRU「空闲时间」时钟精度是秒级（程序毫秒级写完洪泛时热 key 与冷 key 一样新，LRU 不会淘汰它，演示前要 sleep ≥1s）；`lfu-decay-time` 单位是分钟；Redis 8 要 `--enable-debug-command yes` 才能用 DEBUG，`DEBUG SET-ACTIVE-EXPIRE 0` 下惰性删除照样 `expired_keys` +1 并同步 DEL 给从库，从库自己恒为 0。
- Thrift 编译器没有官方 Docker 镜像：Docker Hub 上 `apache/thrift` / `thrift` 都会报 `not found`（不是凭据问题；本机 `credsStore=desktopfallback` 拉公共镜像正常）。可行路径是 `docker run --rm -v "$PWD":/data -w /data alpine:3.20 sh -c "apk add --no-cache thrift && thrift --gen go -out /data/thriftgen /data/idl/x.thrift"`（Alpine 3.20 = 0.20.0）。生成的 Stub 必须与 `apache/thrift` 运行时同代：0.14 起 `TProtocol` 方法带 `ctx`，`thriftgo 0.4.5` 生成的是不带 ctx 的一代，两者互塞都是编译期报错。
- gqlgen v0.17.98 + gqlparser v2.5.64 配对（73.8 实测）：schema 校验要用顶层 `gqlparser.LoadSchema`（自带 Prelude；`validator.LoadSchema` 不带内建标量会报 Undefined type ID）；`validator.Validate` 返回 `gqlerror.List`；列表字段要生成逐条 resolver 必须在 gqlgen.yml 写 `fields: <f>: { resolver: true }`（只写 fieldName 会直接映射结构体字段）；gqlgen 对列表字段**并发**调 resolver——N+1 的墙钟看不出来，伤的是下游连接数；未知字段默认 422 + GRAPHQL_VALIDATION_FAILED，`__schema` 默认 200 开放。
- **两种 quorum 的口径（21.2 已写死，别处别写反）**：多数派 quorum 只有一个 `q = ⌊N/2⌋+1`，在 Raft 里出现**两次**（提交一次、选举一次），两次交集 + 选举限制 ⇒ **已提交的写不丢**；读写 quorum 有 `W`、`R` 两个独立参数，只出现**一次**交集（写∩读），只保证「读看得到最近一次成功的写」，不定序、不防丢、不防脑裂。**Raft/Paxos 是完整共识算法，多数派 quorum 是它内部的一个零件；`W + R > N` 什么算法都不是，只是无主复制的一致性配置条件。** 关键反直觉数字：满足 `W+R>N` 的 `(W,R)` 组合里约 **24%**（N=3..7 共 80 组中的 19 组）允许两次写落在完全不相交的副本上——「把 W 抬到过半数」是充分条件，不是 `W+R>N` 的推论。
- `first-read-gate.py exam` 把工件写到 **skill 目录的 `.audit/`**，不在项目根，验完要手动 cp 到项目 `.audit/`。S 题抽样窗口可能整窗落在表格/列表/代码块上（答「全条目/全代码」= 该段不通过）→ 必须给这些 H2 补引导叙述，并把内联程序压成**单个代码块**（去掉代码块内空行），改完重跑确认输出逐字不变。`verify` 还会把答案文本里的「卡点」二字当未解决标记（报「还挂着卡点，判定却写通过」）——复核轮答案只写「已补齐/已复核 + 行号」，不写「卡点已补」。
- first-read-gate verify 的**答卷格式契约（2026-12-12 实测，脚本比早期版严）**：①答案含「卡点/未解释/没解释/看不懂」任一词就必须有「补法」+「复核：Lxx」（复核后有行号才认），否则直接不合格——所以终轮全部答案写 `ok · 判据/复核：Lxx …`，禁用这些触发词；②S 题首句必须带 `「」`（正则 `首句[:：]\s*[「"]`）；③V 只认裸「通过/打回」；④填充工件按**题号映射**（解析 `- [ ] T57` 填对应 `▸ 答`），按顺序填漏一项就整体错位；⑤关联 H2 被抽中朗读时裸列表 = 不合格 → 给关联节补一句引导叙述（41.6/41.7/41.8 同解法）；⑥判「通过」时任何答案不得留触发词（一票否决不可抵消）。
- **MinIO 分发渠道已变（10.0 实测写死，别再写 `docker run minio/minio`）**：社区版 2025-10 起停发 Docker 镜像（仓库归档，`docker pull` 报 `pull access denied`），`dl.min.io` 全部 410。可靠来源是 GitHub Releases 的**固定版本资产**（`minio.linux-amd64.RELEASE.<ver>` / `mc.linux-amd64.RELEASE.<ver>` 各带 `.sha256sum`），下载后必须核 sha256（资产文件名与校验文件里的名字不同，`sha256sum -c` 会报 "FAILED open or read"，用 `awk '{print $1}'` 比哈希）。10.0 钉的版本：minio `RELEASE.2025-09-07T16-13-09Z`、mc `RELEASE.2025-08-13T08-35-41Z`。mc 没有 `--part-size` 选项（分片自动，ETag 末尾 `-N` 是分片数）；`mc share download` 生成限时 GET URL，改签名一位报 `SignatureDoesNotMatch`、过期报 `AccessDenied: Request has expired`；`mc ilm rule add --expire-days N --prefix X` 用 `mc stat` 的 `ILM: Enabled` 判启用。
- RedisBloom 生产实测（41.8）：`BF.RESERVE key error_rate capacity` 误判率在前容量在后，写反报 `ERR (0 < error rate range < 1)`；容量满自动扩层，`Number of filters > 1` 即容量告警信号；**BF.ADD 遇假阳性返回 0 且不登记**（11 万条约 105 条 = 0.1% 被静默跳过），别拿 ADD 返回 0 当已登记证据；`COPY` 对模块 key 报 `ERR not supported for this module key`，备份/切换只能 RENAME（RENAME 覆盖目标 key）。单机版 `redis:7.4` 镜像没有 BF.*，布隆在 redis-stack-server / Redis 8 才内置。
- 大规模 Redis 写入：`docker exec` 参数列表有上限（BF.MADD 10 万参数直接 argument list too long，分批也不稳），用 `seq | awk | redis-cli --pipe`；但 --pipe 在百万级会出现 replies 正常而 ITEMS 短缺且不稳定复现——对账实验用**中规模（10 万容量 / 11 万条）**，结果干净；跑实验前先 `docker ps` 确认容器还活着（41.8 当天容器消失过一次）。

## 全书口径补充（44.0 MySQL 上手，2026-12-12 写死）

- 44.0 已完成并过首读闸门（退出码 0）。关键实测口径别写反：EXPLAIN 64.2ms（type=ALL）→ 0.421ms（type=ref，rows=94）约 150 倍；amount>0 加了 idx_orders_amount 仍 key=NULL（不覆盖 + 回表贵，优化器不用）；status 50% 选择性时 8.4.6 仍会选索引——别教条说「选择性差就不用」。10 万行内存原理版：全表扫 106.1µs vs 二分 881ns（17 步）。
- MySQL 容器三坑：①首启「初始化实例」探活成功后关闭，就绪探测须「成功后 5 秒复检」；②root 有 CONNECTION_ADMIN 豁免名额，连接打满实验必须用非管理账号才触发 1040；③docker rm -v 只删匿名卷，命名卷须显式 volume rm。
- ssh/scp 显示层改写：回显中密码样串与容器名会被改写（mysql44→mysql44），但文件传输与命令执行保真（md5/xxd 已验）。密码一律放文件 scp 执行，不写内联；真实内容用 grep 计数/xxd 核。

## 全书口径补充（48.0 etcd 上手，2026-12-12 写死）

- 48.0 已完成并过首读闸门（退出码 0）。实测口径别写反：第一次 put 的 `revision=2`（1 号留给空库起点）；`watch --rev=N` 补放 N 以来的全部事件含 DELETE，前提是历史未被 `compact`；压缩后旧号 get/watch 报 `mvcc: required revision has been compacted`，是策略性错误，只能重读当前值从新号续。TTL 到期删除走普通写路径，占新修订号并推 DELETE；过期租约 ID 写入报 `requested lease not found`，别缓存租约 ID；TTL 300 的 keep-alive 间隔约 TTL/3，短窗口只见一条 `keepalived with TTL(300)`。
- 写入两道墙别混：2MB 报 `ResourceExhausted (2097167 vs. 2097152)` 是客户端 gRPC 2MB 上限（请求没出网）；1.6MB 报 `etcdserver: request is too large` 是服务端 `max-request-bytes` 默认 1.5MB。带字节数对比 = 客户端墙，`etcdserver:` 开头 = 服务端墙；结论是不调大，etcd 存小而关键的元数据。
- etcd v3.5 镜像没有 `sh`：重定向/管道只能在宿主机一侧做；`docker exec` 喂 txn 不带 `-i` 报 `Error: EOF`（退出码 3）。txn stdin 三段式（比较/成功/失败）每段末尾都要空行，key 和值都要英文双引号。
- 入门节端口绑定按安全默认写 `-p 127.0.0.1:2379:2379`，2380 单节点不映射；无认证不要暴露局域网，跨机器先 user/role/auth + TLS。
- first-read-gate 新坑：S 抽样窗口整窗落在代码块 → 必须补引导叙述把窗口顶开，改稿后重 exam；T 题候选随稿件改动重排，判据按最后一版工件逐题填。

## 全书口径补充（47.0 Nginx 上手，2026-12-12 写死）

- 47.0 已完成并过首读闸门（退出码 0）。`proxy_pass` 默认改 Host：直连单台上游时后端看到上游「名字:端口」，指到 `upstream` 组时看到组名；Go 的 `httputil.NewSingleHostReverseProxy` 反而保留客户端 Host——别把两者写反，47.1 讲 `proxy_set_header` 时从这里接。
- 上游故障的错误号口径：容器被 stop、IP 回收 → `connect() failed (113: Host is unreachable)`，用户仍 200（upstream 自动换下一台）；IP 在但端口没人监听 → `(111: Connection refused)`，用户也仍 200；名单全挂才 502。坏配置漏分号 → `[emerg] unexpected "}" in nginx.conf:<行号>`，`-t` 和 reload 都拒、老配置继续服务；reload 只换 worker，master PID 不变（`docker top` 看的是宿主机 PID）。
- Nginx 官方镜像 `/var/log/nginx/*.log` 指向 stdout/stderr，取日志用 `docker logs`，不要 `docker exec cat`；挂配置挂整个 `/etc/nginx` 目录，别挂单文件（会读到半截内容）。

## 全书口径补充（49.0 OIDC 上手，2026-12-12 写死）

- 49.0 已完成并过首读闸门（退出码 0）。Keycloak 25.x 初始管理员只认 `KEYCLOAK_ADMIN` / `KEYCLOAK_ADMIN_PASSWORD`（不认 KC_BOOTSTRAP_ADMIN_*）；实测日志出现 `Added user 'admin' to realm 'master'` 才算管理员就绪，`/realms/master` 返回 200 只是 HTTP 探活，两者分开判。start-dev 首次启动 1 核机实测 109.654s（慢到 165s），别用固定 sleep 探活。
- 授权码流程的口径别写反：**浏览器那条路只经手一次性 code + state，令牌只出现在后端 POST /token 的响应里**；三张令牌里 `id_token` 才是身份，`access_token` 是授权、`refresh_token` 是续期。解码 id_token 前两段只是 base64url，不等于验证；必须按 `kid` + `use=sig` + 算法匹配（三条件同时）从 JWKS 挑公钥做 RS256 验签，再核 iss/aud/exp/nonce 四条——顺序是先验签、后核声明。
- 四条失败路径的真实报错别混：code 重放 → 400 `invalid_grant / Code not valid`；client_secret 错 → 401 `unauthorized_client / Invalid client or Invalid client credentials`；redirect_uri 不匹配 → 400 `invalid_grant`（code 已兑过则报 `Code not valid`，两种原文都在 49.0 raw.txt）；篡改 token → `crypto/rsa: verification error`（停在验签，不读声明）。
