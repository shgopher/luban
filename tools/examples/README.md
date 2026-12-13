# tools/examples：书稿的可运行代码

正文里的代码块是**摘录**，完整实现、测试与压测放在这里；每章在对应的代码块后给一句链接。目录名统一为 `<节号>-<slug>`，例如 `0.12-price` 对应 0.12 节。

| 节 | 目录 | 跑法 | 复现什么 |
|---|---|---|---|
| [29.1 领域、子域、限界上下文](../../v2/L2-架构风格/29-领域建模与边界/29.1-领域-子域-限界上下文.md) | [`29.1-domain-boundaries/`](29.1-domain-boundaries/README.md)（含 `production/`、`external/`、`raw/`） | `go run .` 算字段共享率与 Jaccard；`cd production && go build -o lab291 main.go`，`-mode catalog\|inventory\|call\|snapshot`，`/admin/rename?on=0` 与 `-fallback` 为可退 | 20 字段只有 4 个被 ≥3 方共用、平均 9.25/20、catalog∩marketing=0.71；两个真 HTTP 服务的 502 拒连 / 502 契约漂移 / internal 越界编译错、快照不随改价，本机与远程逐字对拍 |
| [29.3 聚合与事务边界](../../v2/L2-架构风格/29-领域建模与边界/29.3-聚合与事务边界.md) | `29.3-aggregate-boundary/`（含 `production/`、`raw/`） | `GO111MODULE=off go run main.go`；`cd production && go run . -mode lost\|guard\|lock\|boundary\|restore`，`-dry-run` 不写库 | 129→159 的版本冲突与三步重试、500/200/100 写/秒手算；MySQL 8.0.46 真实静默覆盖、RowsAffected=0、Error 1205 锁等待超时、跨聚合半成功与补偿 |
| [29.4 领域事件](../../v2/L2-架构风格/29-领域建模与边界/29.4-领域事件.md) | [`29.4-domain-events/`](29.4-domain-events/README.md) | `go run ./principle`；生产版 `./lab294 -mode place` → `relay` → `consume-noack` → `redeliver`，`fail-redis` / `fail-mysql` 为失败路径，`rollback-tx` / `dry-run` 为可退 | 七字段事件与 1000/s×5 消费者=5000 QPS 回查账；MySQL 8.0.46 + Redis 7.4.1 真 outbox，投递失败 pending 保留、ack 前崩溃重投幂等跳过，本机与远程逐字对拍 |
| [29.5 通用语言](../../v2/L2-架构风格/29-领域建模与边界/29.5-通用语言.md) | `29.5-ubiquitous-language/`（含 `principle/`、`production/`、`raw/`） | `GO111MODULE=off go run principle/main.go`；`cd production && go run . -dir fixture -config terms.json` | 10 个别名 / 17 次 / 3 个概念的手算与巡检；生产版按上下文作用域扫真实 Go 文件，含误报、dry-run 与两类配置失败 |
| [29.6 事件风暴工作坊](../../v2/L2-架构风格/29-领域建模与边界/29.6-事件风暴工作坊.md) | [`29.6-event-storm-workshop/`](29.6-event-storm-workshop/README.md)（含 `principle/`、`production/`、`raw/`） | `go build -o bin/principle ./principle && ./bin/principle`；`go build -o bin/health ./production && ./bin/health -wall production/wall.tsv`，`-dry-run` 只报告 | 5 张贴的手算 2/3≈0.67；生产版读 39 行真实清单，3 条告警与 strict 退出码 1、dry-run 退出码 0、文件/格式两类失败路径，本机与远程逐字对拍 |
| [0.1 复杂度分析](../../v2/内功/0-内功/0.1-复杂度分析.md) | `0.1-complexity/` | `go run .`；`go test -run '^$' -bench . -benchmem -count=3` | O(n) vs O(n²) 的次数账、cap 跳变、均摊 vs 最坏、预分配 |
| [0.12 过度设计与模式反模式](../../v2/内功/0-内功/0.12-过度设计与模式反模式.md) | `0.12-price/` | `go test ./bencher -bench . -benchmem -count=3` | 计价三版 18/18/29 行的分派与分配 |
| 同上（后半段） | `0.12-orderid/` | `go test -race ./...`；`go test -tags v0broken -race -run TestV0` | 订单号从无锁到可测的重构；缺陷复现 |
| [0.14 文本处理范式](../../v2/内功/0-内功/0.14-文本处理范式.md) | `0.14-minitpl/` | `go run .` | 词法 → 语法两段流水线 |
| [0.16 浮点数的位表示与近似算法](../../v2/内功/0-内功/0.16-浮点数的位表示与近似算法.md) | `0.16-rsqrt/` | `go test -v -run TestAccuracy ./...`；`go test -run '^$' -bench . -benchmem -count=5` | IEEE 754 拆位、魔数误差、位技巧 vs 硬件开方 |
| [67.2 幂等与防重](../../v2/L4-组件与技术/67-交易与账务/67.2-幂等与防重.md) | `67.2-idem/` | `go run .` | 同一幂等键的二次请求返回首次结果 |
| [67.5 资金安全与风控联动](../../v2/L4-组件与技术/67-交易与账务/67.5-资金安全与风控联动.md) | `67.5-riskrule/` | `go run .` | 规则短路与命中记录 |
| [68.3 实时特征与决策](../../v2/L4-组件与技术/68-风控/68.3-实时特征与决策.md) | `68.3-featurewin/` | `go run .` | 滑动窗口特征 |
| [68.4 名单与画像](../../v2/L4-组件与技术/68-风控/68.4-名单与画像.md) | `68.4-listmatch/` | `go run .` | 黑/白/灰名单优先级 |
| [79.4 冲突处理与共识建立](../../v2/组织/79-技术领导力/79.4-冲突处理与共识建立.md) | `79.4-consensus/` | `go run .` | 三票判共识层次 |
| [11.13 进程间通信选型](../../v2/L0-运行时底座/11-操作系统与内核基础/11.13-进程间通信选型.md) | `11.13-ipcbench/` | `go run . -kind pipe -mode lat` | pipe / unix / tcp / shm 的两进程基准 |
| [37.4 读写分离：主库、从库、复制延迟](../../v2/L3-质量属性/37-扩展性/37.4-读写分离.md) | `37.4-readwrite-split/` | `GO111MODULE=off go run principle/main.go`；`cd production && GOFLAGS=-mod=mod GOPROXY=off go run .`（Docker 起一主一从 MySQL 8.0.46，见 README） | 逻辑时钟手算延迟 200/1200ms 与窗口 300ms；真主从复现「订单不存在」、`Seconds_Behind_Source=NULL` 与心跳 0.4 秒、GTID 等待超时回落、`Error 1290`、拒绝未追平切主与 read-mode 回退 |
| [35.4 故障检测：心跳、φ 值](../../v2/L3-质量属性/35-可用性/35.4-故障检测.md) | `35.4-detector/` | `go run .`；`cd production && docker build -t luban354-probe:1.0 . && docker run ...`（见 README） | 手算 φ / 固定超时对照 / 分级阈值；生产版 Go 探针 + Docker 健康检查，注入依赖失败、liveness 失败与 1.2s 心跳停顿 |
| [40.1 可测试性](../../v2/L3-质量属性/40-可维护性/40.1-可测试性.md) | `40.1-testability/` | `go test -count=1 -v ./principle`；`go test -count=1 -v ./production`；`go test -count=1 -race ./production` | 纯函数 + 注入时钟 + 真实 HTTP 失败路径与竞态检查 |
| [40.2 耦合与内聚度量](../../v2/L3-质量属性/40-可维护性/40.2-耦合与内聚度量.md) | `40.2-coupling-cohesion/` | `go run ./principle`；`go run ./production -in raw/sample.tsv -max-files 0`；`go run ./production -in raw/batch.tsv -max-files 10` | LCOM4 并查集三分量；变更耦合四对文件的 support/置信度；批量提交毁信号 |
| [40.3 文档与知识传递](../../v2/L3-质量属性/40-可维护性/40.3-文档与知识传递.md) | `40.3-knowledge-transfer/` | `GO111MODULE=off go run principle/main.go`；`go run production/main.go . v2/` | HHI / bus factor / 单点模块 / 时间账，生产版从真实 git 历史度量 |
| [40.4 代码可读性与一致性](../../v2/L3-质量属性/40-可维护性/40.4-代码可读性与一致性.md) | `40.4-readability-consistency/` | `GO111MODULE=off go run principle/main.go`；`docker run ... golangci-lint:v2.4.0 golangci-lint run ./...`（bad/ 与 good/ 两目录） | AST 扫描器数四维度；golangci-lint v2 配置与 4→0 issues，含三条真实失败路径 |
| [40.5 变更成本](../../v2/L3-质量属性/40-可维护性/40.5-变更成本.md) | `40.5-change-cost/` | `GO111MODULE=off go run ./principle`；`go run ./production` | 五笔账模型穷举最优批量 B*=5；生产版读真实 git 历史的周批量分布 + 四条失败路径 |
| [40.6 错误处理](../../v2/L3-质量属性/40-可维护性/40.6-错误处理.md) | `40.6-errbench/` | `go run .` | error vs panic+recover 的传播成本 |
| [40.7 错误码体系](../../v2/L3-质量属性/40-可维护性/40.7-错误码体系.md) | `40.7-error-code-contract/` | `go run ./principle`；`go test -count=1 -v ./code` | 四字段契约 + `%w` 穿四层 + net/http 边界只渲染一次，含 %v 断链对照 |
| [58.8 架构优劣的判据](../../v2/L5-工程效能/58-架构治理/58.8-架构优劣的判据.md) | `58.8-archjudge/` | `go run .` | 核心系统伤害值（固定补丁） |
| [68.6 误杀与漏杀的权衡](../../v2/L4-组件与技术/68-风控/68.6-误杀与漏杀的权衡.md) | `68.6-threshold/` | `go run .` | 阈值扫描与最低成本点 |
| [77.4 认知负荷与团队规模](../../v2/组织/77-康威定律与团队拓扑/77.4-认知负荷与团队规模.md) | `77.4-team-size/` | `go run .` | 加人与拆分的边际账 |
| [69.2 设备影子与物模型](../../v2/L4-组件与技术/69-物联网/69.2-设备影子与物模型.md) | `69.2-shadow/` | `go run ./demo`；`go test -race ./shadow` | 物模型校验、delta、版本 CAS、并发 |
| [69.3 海量连接与消息](../../v2/L4-组件与技术/69-物联网/69.3-海量连接与消息.md) | `69.3-batch/` | `go run .` | 上行合并省多少字节 |
| [69.4 边缘计算与断网续传](../../v2/L4-组件与技术/69-物联网/69.4-边缘计算与断网续传.md) | `69.4-edgequeue/` | `go test -race -v ./...` | WAL、ack 水位、崩溃恢复 |
| [69.5 固件升级-OTA](../../v2/L4-组件与技术/69-物联网/69.5-固件升级-OTA.md) | `69.5-ota/` | `go test -race -v ./...` | 清单签名、篡改拒绝 |
| [78.2 平台团队与中台](../../v2/组织/78-技术组织设计/78.2-平台团队与中台.md) | `78.2-platform-roi/` | `go run .` | 自助率回本线与 ROI |
| [77.2 四种团队类型](../../v2/组织/77-康威定律与团队拓扑/77.2-四种团队类型.md) | `77.2-teamfit/` | `go run .` | 五个团队名的分类结果 |
| [83.4 时序图与状态图](../../v2/附录/83-架构文档与表达/83.4-时序图与状态图.md) | `83.4-fsm/` | `go run .` | 状态机三项检查 |
| [73.1 前端架构](../../v2/L4-组件与技术/73-前端与客户端架构/73.1-前端架构.md) | `73-frontend/` | `node bench/probe.js …` | 渲染模式探针、首页快照、nginx 配置 |
| [74 广告与营销架构](../../v2/L4-组件与技术/74-广告与营销架构/74.1-广告系统全景.md) | `74-ad-models/` | `go run ./74.1 … ./74.5` | 五个推演模型 |
| [65.1 租户隔离模型](../../v2/L4-组件与技术/65-多租户SaaS/65.1-租户隔离模型.md) | `65.1-router/` | `go run ./router` | 路由 fail-closed、连接预算 |
| [65.2 数据隔离与合规](../../v2/L4-组件与技术/65-多租户SaaS/65.2-数据隔离与合规.md) | `65.2-export/` | `go run ./export / ./shred` | 导出、探针、密钥擦除 |
| [65.3 计费与配额](../../v2/L4-组件与技术/65-多租户SaaS/65.3-计费与配额.md) | `65.3-meter/` | `go run ./meter / ./quota` | 计量、CAS 预扣、Redis |
| [65.4 定制化与版本管理](../../v2/L4-组件与技术/65-多租户SaaS/65.4-定制化与版本管理.md) | `65.4-config/` | `go run ./config / ./matrix` | 四层覆盖与组合矩阵 |
| [65.5 租户级灰度发布](../../v2/L4-组件与技术/65-多租户SaaS/65.5-租户级灰度发布.md) | `65.5-plan/` | `go run ./plan / ./split` | 分层分批与影响面 |
| [72.1 多语言与本地化](../../v2/L4-组件与技术/72-国际化与多地域/72.1-多语言与本地化.md) | `72.1-i18n/` | `cd code && go run ./cmd/negotiate` | 语言协商、复数、双向文本 |
| [71.1 地理编码与坐标系统](../../v2/L4-组件与技术/71-地理位置服务/71.1-地理编码与坐标系统.md) | `71.1-geo/` | `cd code && go run ./cmd/offset` | 坐标偏移、逆地理、墨卡托 |
| [38.4 加密](../../v2/L3-质量属性/38-安全/38.4-加密.md) | `38.4-encryption/`（含 `principle/`、`production/`、`raw/`） | `GO111MODULE=off go run ./principle`；`cd production && sh gen-certs.sh && go build -o /tmp/luban384demo .` | ECB/GCM 重复块与篡改、信封轮换、PBKDF2、本机 TLS 三种客户端 |
| [38.6 常见攻击](../../v2/L3-质量属性/38-安全/38.6-常见攻击.md) | `38.6-web-attacks/`（含 `principle/`、`production/`、`raw/`） | `GO111MODULE=off go run ./principle`；`GO111MODULE=off go run ./production` + curl | 注入/XSS/CSRF/SSRF/越权/重放六类判定；403/409 五条失败路径与 observe 可退 |
| [38.11 安全应急响应](../../v2/L3-质量属性/38-安全/38.11-安全应急响应.md) | `38.11-security-incident/`（含 `principle/`、`production/`、`raw/`） | `GO111MODULE=off go run principle/main.go`；`bash -n production/sec-forensics.sh`；`MODE=plan ./production/sec-forensics.sh /tmp/sec-plan` | 暴露量时间账、六层易失性取证顺序、三类退出码失败路径与安全组回滚模板 |
| [38.10 供应链安全](../../v2/L3-质量属性/38-安全/38.10-供应链安全.md) | `38.10-信任半径/`（含 `main.go`、`verify.py`、`raw.txt`） | `GO111MODULE=off go run main.go yarn.lock package.json`；`python3 verify.py` | 声明/解析/可达三层信任半径实测（10→1513→497）、深度分布与多版本共存；Go 程序与等价 Python 交叉验证，数字随锁文件变 |
| [38.8 零信任：身份、设备、策略判定](../../v2/L3-质量属性/38-安全/38.8-零信任.md) | `38.8-zero-trust/`（含 `principle/`、`production/`、`raw/`） | `cd principle && go run .`；`cd production && sh run.sh` | 四条件布尔判定 + OPA 1.4.2 策略外置；设备/令牌/来源三类拒绝与 fail-open/closed 回退 |
| [39.1 成本模型与单位经济](../../v2/L3-质量属性/39-成本/39.1-成本模型与单位经济.md) | `39-cost-models/unit/`、`39-cost-models/unit-bill/`（含 `raw/`） | `go run ./unit`；`cd unit-bill && go run .` | 三桶成本、单位经济、账本 CSV |
| [39.2 容量规划](../../v2/L3-质量属性/39-成本/39.2-容量规划.md) | `39-cost-models/cap/`（含 `principle/`、`breakeven/`、`underprovision/`、`raw/`） | `go run ./cap` | 三种买法、分界线、欠配单价 |
| [39.4 弹性与预留实例](../../v2/L3-质量属性/39-成本/39.4-弹性与预留实例.md) | `39-cost-models/ri/` | `go run ./ri` | 承诺折扣盈亏平衡 |
| [39.5 FinOps 与账单治理](../../v2/L3-质量属性/39-成本/39.5-FinOps与账单治理.md) | `39.5-finops-governance/`（原理版两月分解仍在 `39-cost-models/bill/`） | `GO111MODULE=off go run principle/main.go`、`go run production/main.go -bill production/bill.csv -orders 545000` | 三因子拆解、CSV 归因、覆盖率、可退 |
| [39.6 成本驱动的架构决策](../../v2/L3-质量属性/39-成本/39.6-成本驱动的架构决策.md) | `39.6-cost-decision/` + `39-cost-models/tco/` | `GO111MODULE=off go run principle/main.go`、`go run ../39-cost-models/tco/main.go`、`go run production/break-even.go` | 回本周期、三年 TCO 与翻盘门槛 |
| [79.5 技术愿景与路线沟通](../../v2/组织/79-技术领导力/79.5-技术愿景与路线沟通.md) | `79.5-roadmap/` | `go run .` | 分波检查 |
| [80.4 团队能力与技术的匹配](../../v2/组织/80-招聘与技术评估/80.4-团队能力与技术的匹配.md) | `80.4-skillgap/` | `go run .` | 能力矩阵与缺口 |
| [70.1 内容生产与审核](../../v2/L4-组件与技术/70-内容与社交/70.1-内容生产与审核.md) | `70.1-review/` | `cd code && go run .` | 审核状态机与回调乱序 |
| [66.1 长连接网关](../../v2/L4-组件与技术/66-即时通信与音视频/66.1-长连接网关.md) | `66.1-gateway/` | `cd code && go run ./cmd/...` | WebSocket 网关与压测 |
| [43.5 积压与背压](../../v2/L4-组件与技术/43-消息队列/43.5-积压与背压.md) | `43.5-queue/` | `cd 43.5-queue && go test ./...` | 93 行内存队列（vendored） |
| [68.1 风控系统架构](../../v2/L4-组件与技术/68-风控/68.1-风控系统架构.md) | `68.1-latency/` | `cd 68.1-latency && go run .` | 决策链 P50/P99 与降级 |
| [68.4 名单与画像](../../v2/L4-组件与技术/68-风控/68.4-名单与画像.md) | `68.4-bloom/` | `cd 68.4-bloom && go run .` | 布隆假阳性与容量 |
| [66.2 消息可靠投递与离线](../../v2/L4-组件与技术/66-即时通信与音视频/66.2-消息可靠投递与离线.md) | `66.2-delivery/` | `cd code && go run ./cmd/inbox` | 去重、ACK 策略、离线 |
| [66.3 多端同步](../../v2/L4-组件与技术/66-即时通信与音视频/66.3-多端同步.md) | `66.3-sync/` | `cd code && go run ./cmd/sim` | 协议、成本、同步 API |
| [66.4 音视频信令与媒体传输](../../v2/L4-组件与技术/66-即时通信与音视频/66.4-音视频信令与媒体传输.md) | `66.4-media/` | `cd code && go run ./cmd/turnserver` | WebRTC 信令与 TURN |
| [66.5 群聊与消息扩散](../../v2/L4-组件与技术/66-即时通信与音视频/66.5-群聊与消息扩散.md) | `66.5-group/` | `cd code && go run .` | 扩散与回执 |
| [66.6 流媒体处理](../../v2/L4-组件与技术/66-即时通信与音视频/66.6-流媒体处理.md) | `66.6-hls/` | `bash gen_source.sh` | HLS/DASH/FLV 脚本 |
| [70.2 Feed 流架构](../../v2/L4-组件与技术/70-内容与社交/70.2-Feed流架构.md) | `70.2-feed/` | `cd code && go run ./cmd/paging` | 翻页、推拉混合、ZSet |
| [70.3 关注关系与扩散](../../v2/L4-组件与技术/70-内容与社交/70.3-关注关系与扩散.md) | `70.3-fanout/` | `cd code && go run ./cmd/fanout` | 写扩散/读扩散基准 |
| [70.4 互动计数](../../v2/L4-组件与技术/70-内容与社交/70.4-互动计数.md) | `70.4-counter/` | `cd code && go run ./cmd/e1_bitmap` | Bitmap/Pipeline/MySQL/批量 |
| [71.2 GeoHash 与空间索引](../../v2/L4-组件与技术/71-地理位置服务/71.2-GeoHash与空间索引.md) | `71.2-geohash/` | `cd code && go run .` | GeoHash/R-Tree/S2 |
| [71.3 附近的人与距离计算](../../v2/L4-组件与技术/71-地理位置服务/71.3-附近的人与距离计算.md) | `71.3-nearby/` | `cd code && go run ./cmd/dist` | 距离、隐私栅格、Redis Stream |
| [71.4 轨迹存储与查询](../../v2/L4-组件与技术/71-地理位置服务/71.4-轨迹存储与查询.md) | `71.4-trajectory/` | `cd code && go run .` | 轨迹编码、压缩、查询 |
| [72.2 多时区处理](../../v2/L4-组件与技术/72-国际化与多地域/72.2-多时区处理.md) | `72.2-zones/` | `cd code && go run ./cmd/b-dst` | DST、时区历史、缩写 |
| [72.3 多币种与汇率](../../v2/L4-组件与技术/72-国际化与多地域/72.3-多币种与汇率.md) | `72.3-money/` | `cd code && go run ./cmd/money` | 货币换算与 ISO/CLDR 数据 |
| [72.4 多地域部署与就近接入](../../v2/L4-组件与技术/72-国际化与多地域/72.4-多地域部署与就近接入.md) | `72.4-region/` | `—（测量数据 fixture）` | DNS/ECS/RTT/geoip 采样 |
| [72.5 跨地域读写与一致性](../../v2/L4-组件与技术/72-国际化与多地域/72.5-跨地域读写与一致性.md) | `72.5-sync/` | `cd code && go run .` | 跨地域复制与陈旧度 |
| [75 供应链与物流架构](../../v2/L4-组件与技术/75-供应链与物流架构/75.1-供应链计划与库存.md) | `75-scm-models/` | `go run ./75.1 … ./75.5` | 五个推演模型 |
| [76 金融核心架构](../../v2/L4-组件与技术/76-金融核心架构/76.1-金融系统全景与账务.md) | `76-fin-models/` | `go run ./76.1 … ./76.5` | 五个模型 |
| [84.11 从零设计限流框架](../../v2/附录/84-典型案例/84.11-从零设计限流框架.md) | `84.11-limitfw/` | `go test -race ./...`；`go test -run '^$' -bench . -benchmem -count=3` | 单机限流框架、分片与热点 key 对照 |
| [0.13 编程范式](../../v2/内功/0-内功/0.13-编程范式.md) | `0.13-genbench/` | `go run .` | 泛型基准、装饰器与递归、撤销栈、重试、回溯染色、规则表、状态机 |
| [68.1 风控系统架构](../../v2/L4-组件与技术/68-风控/68.1-风控系统架构.md) | `68.1-riskbudget/` | `go run .` | 决策链各环节耗时预算 |
| [77.3 团队边界与架构边界的对齐](../../v2/组织/77-康威定律与团队拓扑/77.3-团队边界与架构边界的对齐.md) | `77.3-handoff/` | `go run .` | 调用链跳数与跨团队数 |
| [77.4 认知负荷与团队规模](../../v2/组织/77-康威定律与团队拓扑/77.4-认知负荷与团队规模.md) | `77.4-cogload/` | `go run .` | 团队认知负荷 |
| [78.2 平台团队与中台](../../v2/组织/78-技术组织设计/78.2-平台团队与中台.md) | `78.2-adoption/` | `go run .` | 平台采用率与豁免 |
| [80.1 技术岗位的能力模型](../../v2/组织/80-招聘与技术评估/80.1-技术岗位的能力模型.md) | `80.1-level/` | `go run .` | 能力项→职级 |
| [80.2 面试设计与提问法](../../v2/组织/80-招聘与技术评估/80.2-面试设计与提问法.md) | `80.2-hiring/` | `go run .` | 加权评分与硬门槛 |
| [80.3 如何判断架构能力](../../v2/组织/80-招聘与技术评估/80.3-如何判断架构能力.md) | `80.3-archreview/` | `go run .` | 四维评分取最弱项 |
| [81.3 技术分享与成长机制](../../v2/组织/81-技术文化与知识管理/81.3-技术分享与成长机制.md) | `81.3-arts/` | `go run .` | 出勤与完成率 |
| [82.4 原型验证](../../v2/附录/82-架构设计方法/82.4-原型验证.md) | `82.4-spike/` | `go run .` | 原型通过判据 |
| [83.6 技术演讲](../../v2/附录/83-架构文档与表达/83.6-技术演讲.md) | `83.6-talk/` | `go run .` | 页数→时长预算 |
| [84.3 支付](../../v2/附录/84-典型案例/84.3-支付.md) | `84.3-pnl/` | `go run .` | P&L 与资损容忍 |
| [67.1 交易流程建模](../../v2/L4-组件与技术/67-交易与账务/67.1-交易流程建模.md) | `67.1-txnstate/` | `go run .` | 状态机合法/非法迁移 |
| [67.3 对账与差异处理](../../v2/L4-组件与技术/67-交易与账务/67.3-对账与差异处理.md) | `67.3-recon/` | `go run .` | 长款/短款/金额不一致 |
| [67.4 复式记账与账务模型](../../v2/L4-组件与技术/67-交易与账务/67.4-复式记账与账务模型.md) | `67.4-ledger/` | `go run .` | 借贷平衡校验 |
| [68.2 规则引擎](../../v2/L4-组件与技术/68-风控/68.2-规则引擎.md) | `68.2-ruleengine/` | `go run .` | 规则优先级与短路 |
| [68.5 设备指纹](../../v2/L4-组件与技术/68-风控/68.5-设备指纹.md) | `68.5-devfp/` | `go run .` | 相似度阈值 |
| [67.5 资金安全与风控联动](../../v2/L4-组件与技术/67-交易与账务/67.5-资金安全与风控联动.md) | `67.5-cases/` | `go run .` | 三级联动 10 组用例 |
| [68.3 实时特征与决策](../../v2/L4-组件与技术/68-风控/68.3-实时特征与决策.md) | `68.3-feature-ablation/` | `go run .` | 三档特征消融 |
| [79.1 技术决策的推动](../../v2/组织/79-技术领导力/79.1-技术决策的推动.md) | `79.1-lead/` | `go run .` | 决策权重→流程轻重 |
| [82.2 容量估算](../../v2/附录/82-架构设计方法/82.2-容量估算.md) | `82.2-capacity/` | `go run .` | QPS→并发→机器数 |
| [18.5 故障检测与切换](../../v2/L1-分布式原理/18-数据复制/18.5-故障检测与切换.md) | `18.5-failover/` | `go run .` | 故障检测参数与切换 |
| [22.3 故障检测器与φ值](../../v2/L1-分布式原理/22-故障模型与理论边界/22.3-故障检测器与φ值.md) | `22.3-phi/` | `go run .` | φ 值阈值与误判 |
| [25.5 分布式快照](../../v2/L1-分布式原理/25-并发、冲突与幂等/25.5-分布式快照.md) | `25.5-snapshot/` | `go run .` | FIFO / 非 FIFO 两组快照 |
| [10.6 元数据管理与副本放置](../../v2/L0-运行时底座/10-存储基础设施/10.6-元数据管理与副本放置.md) | `10.6-replica-placement/` | `go run .` | 副本放置的组合概率 |
| [9.6 边缘计算模型](../../v2/L0-运行时底座/9-CDN与边缘/9.6-边缘计算模型.md) | `9.6-edge-model/` | `go run .` | 边缘比例与回源带宽 |
| [15.3 内存分配与逃逸分析](../../v2/L0-运行时底座/15-语言运行时/15.3-内存分配与逃逸分析.md) | `15.3-alloc/` | `go test -run '^$' -bench . -benchmem -count=3` | 栈/堆、预分配、拼接的分配账 |
| [15.6 并发原语 (channel / context / sync)](../../v2/L0-运行时底座/15-语言运行时/15.6-并发原语.md) | `15.6-concurrency/` | `go run .`；`go test -run '^$' -bench . -benchmem -count=3` | channel 五用法、原语单价、分片缓存行 |
| [15.10 给新时代的 Go 编程](../../v2/L0-运行时底座/15-语言运行时/15.10-给新时代的Go编程.md) | `15.10-modern-go/` | `go run .`；`go test ./...` | 版本门禁与 go fix 迁移 |
| [15.12 Go 语义陷阱：编译器不报的 11 个错](../../v2/L0-运行时底座/15-语言运行时/15.12-Go语义陷阱.md) | `15.12-go-semantics/` | `go run .`；`go test -race ./...`；`go test -run '^$' -bench . -benchmem -count=3` | 11 个语义坑、slice/string 内存实测、oldloop 对照 |
| [2.2 业务流程建模](../../v2/需求/2-业务与领域建模/2.2-业务流程建模.md) | `2.2-bpmn-path/` | `python3 path_cost.py` | BPMN 路径期望时长 |
| [2.4 从业务模型到系统边界](../../v2/需求/2-业务与领域建模/2.4-从业务模型到系统边界.md) | `2.4-coupling/` | `python3 coupling.py` | 切边界后的耦合账 |
| [18.6 脑裂与防护](../../v2/L1-分布式原理/18-数据复制/18.6-脑裂与防护.md) | `18.6-fencing/` | `python3 sim.py` | fencing 与重复入账 |
| [12.7 集中式与非集中式](../../v2/L0-运行时底座/12-集群资源调度/12.7-集中式与非集中式.md) | `12.7-controlplane/` | `go run .` | M/M/1 排队、offer 过期、冲突率与分片账 |
| [21.13 PBFT](../../v2/L1-分布式原理/21-共识与选主/21.13-PBFT.md) | `21.13-pbft/` | `go run .` | quorum 相交、每请求消息数、视图切换交集 |
| [21.14 PoW 与中本聪共识](../../v2/L1-分布式原理/21-共识与选主/21.14-PoW与中本聪共识.md) | `21.14-pow/` | `go run .` | 哈希难题、双花概率、难度调整 |
| [22.6 拜占庭将军问题](../../v2/L1-分布式原理/22-故障模型与理论边界/22.6-拜占庭将军问题.md) | `22.6-byzantine/` | `go run .` | OM(1) 三场景、消息数、3f+1 下界 |
| [24.10 本地事务的工程落地：GORM 三种写法与事务对象](../../v2/L1-分布式原理/24-分布式事务/24.10-本地事务的工程落地.md) | `24.10-txctx/` | `go run .` | tx 沿 ctx 传递的四种命运：回滚 / 孤儿行 / 悬挂 / 保存点 |
| [25.2 MVCC](../../v2/L1-分布式原理/25-并发、冲突与幂等/25.2-MVCC.md) | `25.2-mvcc/` | `python3 sim.py` | 版本链与可见性 |
| [32 章概论](../../v2/L2-架构风格/32-数据模式/0-概论.md) | [`32.0-overview/`](32.0-overview/README.md) | `go run .` | 三笔账：读写分家快约 15532 倍、陈旧窗口 10000 行、重建交叉点 d*=68.3%（本机与远程 Linux 两档回显逐字一致） |
| [32.1 CQRS](../../v2/L2-架构风格/32-数据模式/32.1-CQRS.md) | [`32.1-cqrs/`](32.1-cqrs/README.md) | `go run .`（原理版）；`go run . init/place/pay/project/query/replay`（生产版，MySQL 8.0.46） | 6 事件手算读己之写、20 万事件查询形状；真库 lag=2、回退读主表、重复投递幂等 |
| [32.2 物化视图：预计算、刷新方式、陈旧窗口](../../v2/L2-架构风格/32-数据模式/32.2-物化视图.md) | [`32.2-materialized-view/`](32.2-materialized-view/README.md) | `go run .`（原理版）；`ssh root@<host> 'bash -s' < run-remote.sh`（生产版，PostgreSQL 16.4） | 20 万订单构建一次 / 1000 次查视图 vs 扫表；裸聚合 143.340ms、MV 点查 0.011ms、陈旧 1000 行 / 2.026 秒、三条失败路径与幂等增量 |
| [32.3 读写模型分离](../../v2/L2-架构风格/32-数据模式/32.3-读写模型分离.md) | [`32.3-n-plus-one/`](32.3-n-plus-one/README.md) | `go run .`（原理版，纯 map）；`cd production && go run .`（真 SQLite）；`go run . -rtt 200us` | 内存里 N+1 与批量同为 map 查找、耗时同量级；真库约 5001 条 SQL vs 1 条 JOIN，加 0.2ms 往返后约 1 秒（本机与远程 Linux 两档回显） |
| [32.4 事件溯源](../../v2/L2-架构风格/32-数据模式/32.4-事件溯源.md) | [`32.4-event-sourcing/`](32.4-event-sourcing/README.md) | `go run .`（原理版，20 万事件回放）；`go run . -cmd append/rebuild/snapshot/...`（生产版，SQLite 3.46.0） | 全量 0.135ms vs 90% 快照 0.013ms、余额 85712 一致；真库重复 seq 与旧快照两条失败路径、回滚 105→70 |
| [32.5 投影与重建](../../v2/L2-架构风格/32-数据模式/32.5-投影与重建.md) | `32.5-rebuild-cost/` | `python3 rebuild_cost.py` | 全量 vs 增量重建 |
| [32.6 共享数据库反模式](../../v2/L2-架构风格/32-数据模式/32.6-共享数据库反模式.md) | [`32.6-shared-db/`](32.6-shared-db/README.md) | `cd principle && go run .`；`cd production && MODE=shared/snapshot/limited/separate PG_DSN=... go run -mod=vendor .` | 三模块归属表手算跨模块 JOIN；PostgreSQL 16.4 真库四模式：共享 JOIN 成功、快照降级成功、权限拒绝 42501、跨库解析失败 0A000 |
| [43.7 延迟消息与定时消息](../../v2/L4-组件与技术/43-消息队列/43.7-延迟消息与定时消息.md) | `43.7-delay-timer/` | `./run-rocketmq.sh levels`；`./run-rocketmq.sh timer`；`./run-rocketmq.sh restart`；`./run-rocketmq.sh burst`；`./run-rocketmq.sh limit`；`go run ./principle`；`./run-mysql.sh` | 档位 18 值、TIMER_DELIVER_MS 任意时刻、跨 broker 重启、同秒尖峰、3 天上限、时间轮误差、MySQL 落盘扫描崩溃恢复 |
| [43.9 存储与索引](../../v2/L4-组件与技术/43-消息队列/43.9-存储与索引.md) | `43.9-storage-index/` | `go run ./principle`；`go run ./compress`；`./run-kafka.sh all`；`./run-rocketmq.sh all` | 稀疏 vs 稠密索引、Kafka 段滚动/删索引重建/截断恢复、RocketMQ CommitLog 混写/ConsumeQueue N×20、磁盘满 CODE 14 |
| [63.5 推荐效果评估与AB](../../v2/L4-组件与技术/63-推荐系统/63.5-推荐效果评估与AB.md) | `63.5-srm/` | `python3 srm_peek.py` | SRM 分流异常 |
| [66.2 消息可靠投递与离线](../../v2/L4-组件与技术/66-即时通信与音视频/66.2-消息可靠投递与离线.md) | `66.2-funnel/` | `python3 funnel.py` | 通知漏斗与成本 |
| [68.2 规则引擎](../../v2/L4-组件与技术/68-风控/68.2-规则引擎.md) | `68.2-rules-bench/` | `python3 rules_bench.py` | 硬编码 vs 决策表 |
| [10.7 纠删码与副本的取舍](../../v2/L0-运行时底座/10-存储基础设施/10.7-纠删码与副本的取舍.md) | `10.7-ec/` | `go run .` | EC 参数扫描 |
| [12.5 公平调度算法](../../v2/L0-运行时底座/12-集群资源调度/12.5-公平调度算法.md) | `12.5-drf/` | `go run .` | DRF 主导资源公平 |
| [13.3 网络隔离与最小暴露面](../../v2/L0-运行时底座/13-基础设施安全/13.3-网络隔离与最小暴露面.md) | `13.3-exposure/` | `go run .` | 暴露面清单分级 |
| [14.1 多环境隔离](../../v2/L0-运行时底座/14-环境与基础设施即代码/14.1-多环境隔离.md) | `14.1-env-isolation/` | `go run .` | 四档隔离成本与风险 |
| [20.5 三种算法对比](../../v2/L1-分布式原理/20-分布式互斥/20.5-三种算法对比.md) | `20.5-mutex-compare/` | `go run .` | 分布式互斥算法对比 |
| [25.3 冲突检测与解决策略](../../v2/L1-分布式原理/25-并发、冲突与幂等/25.3-冲突检测与解决策略.md) | `25.3-conflict/` | `go run .` | 版本向量 vs LWW |
| [31 章概论](../../v2/L2-架构风格/31-事件驱动/0-概论.md) | [`31.0-overview/`](31.0-overview/README.md) | `go run .` | 三笔账：加下游命令 4 条对事件 1 条、5 步编排 11 条对协同 15 条、2 万条事件丢 443 / 重复 963 加幂等归零（本机与远程 Linux 两档回显逐字一致） |
| [31.2 事件驱动架构](../../v2/L2-架构风格/31-事件驱动/31.2-事件驱动架构.md) | [`31.2-event-driven/`](31.2-event-driven/README.md) | `go run . carried` / `go run . notify`；`cd bench && go run .`；远程 Redis 7.4.1 生产版 | 4 条事件的通知型 vs 携带状态型；2 万次回查基准；至少一次投递、幂等、死信、PEL 重放与位点回退 |
| [31.1 事件、命令、消息：分清三种语义](../../v2/L2-架构风格/31-事件驱动/31.1-事件命令与消息.md) | [`31.1-command-event-message/`](31.1-command-event-message/README.md) | `GO111MODULE=off go run main.go`；`bash verify.sh`（Docker 起 redis:7.4.1-alpine，见 README） | 命令接受 / 拒绝 / 幂等重放，事件广播 / 死信 / 回放；远程 Redis Streams 真回显 |
| [31.3 编排 vs 协同](../../v2/L2-架构风格/31-事件驱动/31.3-编排与协同.md) | [`31.3-orchestration-choreography/`](31.3-orchestration-choreography/README.md) | `cd principle && go run .`；`cd production && go run . -addr 127.0.0.1:56379 -mode orchestration\|choreography`（Redis 见 README） | 5 步 Saga 投递 11 vs 15、4 步补偿 3/3 vs 2/3；真 Redis Pub/Sub、崩溃续跑、dry-run 可退 |
| [78.4 跨团队协作与接口人](../../v2/组织/78-技术组织设计/78.4-跨团队协作与接口人.md) | `78.4-interface-cost/` | `go run .` | 接口人数量与响应时间 |
| [82.4 原型验证](../../v2/附录/82-架构设计方法/82.4-原型验证.md) | `82.4-prototype-roi/` | `go run .` | 原型的回本点 |
| [64.10 多 Agent 编排](../../v2/L4-组件与技术/64-机器学习系统/64.10-多Agent编排.md) | [`64.10-agent-orchestration/`](64.10-agent-orchestration/README.md) | `docker build -t luban-64.10-agent . && docker run --rm luban-64.10-agent` | worktree 隔离 + tmux 会话托管 + 状态盲区 |

| [36.5 单元化 / Set 化架构](../../v2/L3-质量属性/36-灾备/36.5-单元化-Set化架构.md) | [`36.5-cellfit/`](36.5-cellfit/README.md) | `go run .`；`go test ./...` | 五道门：爆炸半径 / P99 税 / 回本 |
| [36.6 切换时的数据一致性](../../v2/L3-质量属性/36-灾备/36.6-切换时的数据一致性.md) | [`36.6-cutover-consistency/`](36.6-cutover-consistency/README.md) | `GO111MODULE=off go run main.go`；`cd production && GOFLAGS=-mod=mod go run .`（Docker 起 MySQL 8.0.46，见 README） | 四策略的丢失/冲突/被拒账（110 秒 55 万条）；真 MySQL 的 epoch fencing、旧主写被拒、双主冲突、错误密码与可退 |
| [36.4 两地三中心与多活](../../v2/L3-质量属性/36-灾备/36.4-两地三中心与多活.md) | [`36.4-topology-ledger/`](36.4-topology-ledger/README.md) | `GO111MODULE=off go run main.go` | 四种拓扑的 RPO/RTO/可用性/成本账；带宽降到 50 MB/s、一次下单三次异地写、双活只建 1.2 倍容量三条失败路径 |
| [46.7 数据库的架构定位与部署拓扑选型](../../v2/L4-组件与技术/46-数据架构/46.7-数据库架构定位与部署拓扑选型.md) | [`46.7-topology/`](46.7-topology/README.md) | `go run .`；`go test ./...`；`mysql-repl/verify.sh`（Docker） | 七种拓扑的容量、成本与 RTO 账 |
| [第 39 章 成本 · 概论](../../v2/L3-质量属性/39-成本/0-概论.md) | [`39-overview/`](39-overview/README.md) | `go run .` | 三把尺子：单均 0.1217→0.0867（地板 0.0817）、承诺盈亏平衡 65%、账单拆解 +45350 元 |
| [第 34 章 性能 · 概论](../../v2/L3-质量属性/34-性能/0-概论.md) | [`34-overview/`](34-overview/README.md) | `go run .` | 1600 QPS 小系统五档容量账：CPU 恒压 66.7%、共享连接池 10%→120%，1600 之后加机器无效 |
| [第 40 章 可维护性 · 概论](../../v2/L3-质量属性/40-可维护性/0-概论.md) | [`40-overview/`](40-overview/README.md) | `go run .` | 三把尺子：假时钟免连库、改定义动 3/1 处、五笔账最优批量 B*=5（2802 元） |
| [第 35 章 可用性 · 概论](../../v2/L3-质量属性/35-可用性/0-概论.md) | [`35.0-overview/`](35.0-overview/README.md) | `go run .` | 几个 9 换算成年停机 87h36m→5m15s；MTBF 翻倍与 MTTR 减半等价；双副本独立 99.99% / 共享 99% |
| [第 36 章 灾备 · 概论](../../v2/L3-质量属性/36-灾备/0-概论.md) | [`36.0-overview/`](36.0-overview/README.md) | `go run .` | 预算阶梯三级单价 0.03 / 0.53 / 35 倍每小时，判断该不该爬到最后一级 |
| [第 44 章 数据库 · 概论](../../v2/L4-组件与技术/44-数据库/0-概论.md) | [`44-overview/`](44-overview/README.md) | `go run .` | 12 行表三变量：读 3→1 页、写 1→2 处、扫 3→1 片；raw 存 MySQL 8.0.46 的 EXPLAIN / Handler_read_* 真机回显 |
| [44.7 SQL 与查询优化](../../v2/L4-组件与技术/44-数据库/44.7-SQL与查询优化.md) | [`44.7-sql-semantics/`](44.7-sql-semantics/README.md) | `mysql < verify.sql`（Docker 起 mysql:8.0，见 README） | `COUNT` 的 NULL、`GROUP BY` 的 NULL 组、`HAVING` 别名、`CAST` 与字符长度 |
| [44.10 事务与隔离级别的实现：锁、MVCC](../../v2/L4-组件与技术/44-数据库/44.10-事务与隔离级别.md) | [`44.10-mvcc-lab/`](44.10-mvcc-lab/README.md) | `go run principle/main.go`；`bash code/run.sh`（本地 Docker）或 `bash code/run-remote.sh`（远程已有容器，不删远程对象） | RR/RC 可见性、一致性快照、幻读、写偏斜与 `FOR UPDATE` 修复、1205/1231/1062 失败路径、长事务 HLL；连续 BEGIN/SAVEPOINT |
| [44.7 SQL 与查询优化](../../v2/L4-组件与技术/44-数据库/44.7-SQL与查询优化.md) | [`44.7-join-lab/`](44.7-join-lab/README.md) | `bash code/run.sh`（Docker 起 mysql:8.0，见 README） | NLJ / hash join / Simple NLJ 的耗时差、`straight_join` 反转顺序、`ON` vs `WHERE`、MRR 与 BKA |
| [44.7 SQL 与查询优化](../../v2/L4-组件与技术/44-数据库/44.7-SQL与查询优化.md) | [`44.7-slow-sql-case/`](44.7-slow-sql-case/README.md) | `go run bench.go`（MySQL 8.0.46 + 驱动，见 README） | 20 万行慢 SQL 的 digest / `EXPLAIN ANALYZE` / 错索引 / 覆盖索引 / P99 回归与回退 |
| [44.8 索引原理](../../v2/L4-组件与技术/44-数据库/44.8-索引原理.md) | [`44.8-index-lab/`](44.8-index-lab/README.md) | `bash code/run.sh`（Docker 起 mysql:8.0，见 README） | 页分裂与页利用率、覆盖索引与 ICP、ORDER BY 走索引、change buffer merge |
| [44.9 查询调优：执行计划与慢日志](../../v2/L4-组件与技术/44-数据库/44.9-执行计划与慢查询.md) | [`44.9-explain-slowlog/`](44.9-explain-slowlog/README.md) | `go run cost-model.go` + `docker exec ... < *.sql`（MySQL 8.0.46，见 README） | 真实 EXPLAIN 四种 type、EXPLAIN ANALYZE 估算 vs 实际、297ms→2.44ms 翻转与反例、Cardinality 陈旧、慢日志/digest 聚合、SHOW PROFILE 与三条报错 |
| [44.11 锁：行锁、间隙锁、意向锁、死锁](../../v2/L4-组件与技术/44-数据库/44.11-锁.md) | [`44.11-lock-lab/`](44.11-lock-lab/README.md) | `bash code/run.sh`（Docker 起 mysql:8.0.46，见 README）；`cd principle && go run main.go` 跑原理版 | `data_locks` 里的加锁范围、唯一键冲突死锁、`insert ... select` 源表锁、`limit` 缩锁；raw 存远程 8.0.46 实测回显 |
| [44.12 连接池](../../v2/L4-组件与技术/44-数据库/44.12-连接池.md) | [`44.12-connection-pool/`](44.12-connection-pool/README.md) | `go run code/principle.go`（原理版）；`./pool <mode>`（生产版，连 mysql:8.0.46，见 README） | 建连成本 11×、池大小扫描拐点、`context deadline exceeded` vs `ERROR 1040`、失效连接自动重试、连接泄漏 `db.Stats()`、GORM 搭桥 |
| [44.13 主从复制与读写分离](../../v2/L4-组件与技术/44-数据库/44.13-主从复制与读写分离.md) | [`44.13-repl-lab/`](44.13-repl-lab/README.md) | `bash code/run.sh`（Docker 起 mysql:8.0，见 README） | GTID 与位点、`select 1` 判活的盲区、大事务 binlog 体量 |
| [44.14 分库分表](../../v2/L4-组件与技术/44-数据库/44.14-分库分表.md) | [`44.14-sharding-splitting/`](44.14-sharding-splitting/README.md) | `go run code/principle.go`（原理版）；`bash production/run.sh`（ShardingSphere-Proxy 5.5.0 + MySQL 8.0.46，见 README） | 基因法路由、单片 vs 广播的 Actual SQL 日志、深分页 1680→80 行、扩容搬 50%、删规则回退坑 |
| [44.15 NoSQL 四类：KV、文档、列族、图](../../v2/L4-组件与技术/44-数据库/44.15-NoSQL四类.md) | [`44.15-nosql-four-types/`](44.15-nosql-four-types/README.md) | `go run code/principle.go`；`sh code/{redis,mongo,cassandra,neo4j}-demo.sh`（本机 Docker，见 README） | 同一批 6 笔订单的四条访问路径；Redis `WRONGTYPE`、MongoDB `COLLSCAN`→`IXSCAN` 与 67→77 字节、Cassandra row key 设计事故、Neo4j 两跳 4 顶点与 `DbHits` 7→2 |
| [44.17 时序数据库：Gorilla 压缩、时间分区、TTL](../../v2/L4-组件与技术/44-数据库/44.17-时序数据库.md) | [`44.17-timeseries/`](44.17-timeseries/README.md) | `cd principle && go run main.go`（原理版）；`bash production/run.sh` + `verify2.sh` + `verify3.sh`（远程复用 ClickHouse 24.8.14.39 容器，不删远程对象） | DoD 三点手算 82 bit / XOR 78 bit；63360 点生产写入、15840 行分钟聚合、按天/按小时 TTL 对照、EXPLAIN 1/3 分区、Gorilla 公平对照省 3.8%、四条失败路径 |
| [44.18 向量数据库：IVF、HNSW、过滤、召回](../../v2/L4-组件与技术/44-数据库/44.18-向量数据库.md) | [`44.18-vector-recall-filter/`](44.18-vector-recall-filter/README.md) | `cd principle && go run .`（原理版）；`bash production/run.sh`（pgvector/pgvector:pg17 + Go pgx，见 README，不删远程对象） | 6 条 2 维手算 nprobe 漏召回 66.7%→100%；12000 条 16 维 IVF recall 0.440/0.865/1.000；后过滤剩 0 条、前过滤 3 条命中 1/10、分区 HNSW 10 条 recall 1.000；五条失败路径 |
| [44.19 分布式数据库：TrueTime、TSO、HLC](../../v2/L4-组件与技术/44-数据库/44.19-分布式数据库.md) | [`44.19-distributed-db/`](44.19-distributed-db/README.md) | `cd principal && go run main.go`；`cd production && go run . -mode tidb|crdb -dsn ...`（TiDB 8.5.2 本机 unistore + 远程 CockroachDB 24.3.5，见 README，不删远程对象） | 三种时间戳同输入对照、ε→2ε 延迟模型；TiDB 真 TSO 与 Error 9007、CockroachDB `SQLSTATE 40001` 与整事务重试；三节点 PD/TiKV 未跑通已标边界 |
| [44.20 分布式事务的实现](../../v2/L4-组件与技术/44-数据库/44.20-分布式事务的实现.md) | [`44.20-distributed-tx/`](44.20-distributed-tx/README.md) | `GOFLAGS=-p=1 go run principle/main.go`（原理版）；`bash code/run.sh`（Redis 7.4.12 + go-redis，见 README） | 2PC 悬挂、主键决定与读者前滚/回滚、failpoint 崩溃注入、TTL 到期、写写冲突与 dry-run 可退 |
| [44.23 未读数系统：偏移量、快照差、去重表](../../v2/L4-组件与技术/44-数据库/44.23-未读数系统.md) | [`44.23-unread-system/`](44.23-unread-system/README.md) | `go run code/principle.go`（原理版）；`GOFLAGS=-mod=mod go run production.go`（生产版连 Redis 7.4.12 + MySQL 8.0.46，见 README，不删远程对象） | 偏移量 1030−1024=6、红点双时间戳、快照求和 7→8；LRU 淘汰 `evicted_keys:25` 快照归零；联合唯一键 5 投→3 行、重复键 1062、生产版 Go 6/2/1062；RESP 两行踩坑得 1026 | 
| [44.24 发号器与全局 ID：号段、Snowflake、时钟回拨](../../v2/L4-组件与技术/44-数据库/44.24-发号器与全局ID.md) | [`44.24-id-generator/`](44.24-id-generator/README.md) | `cd principle && go run .`（原理版）；`bash run-remote.sh`（Go 1.27.1 + MySQL 8.0.46，见 README，不删远程对象） | 回拨 1ms 重号与防护、位反解、号段双 buffer 预取、8000 并发唯一性、2000:2 取号对照、1205/1062/deadlock 四条失败路径 |
| [44.25 MySQL 运维与故障处置](../../v2/L4-组件与技术/44-数据库/44.25-MySQL运维与故障处置.md) | [`44.25-mysql-ops-lab/`](44.25-mysql-ops-lab/README.md) | `bash code/run.sh`（Docker 起 mysql:8.0.46，不删容器；见 README） | binlog 闪回与误删恢复、自增跳号、`int/bigint unsigned` 到顶的两种报错、分区裁剪、权限快照、`KILL QUERY`、延迟从库 |
| [44.26 一条 SQL 的一生](../../v2/L4-组件与技术/44-数据库/44.26-MySQL一条SQL的一生.md) | [`44.26-mysql-lifecycle/`](44.26-mysql-lifecycle/README.md) | `bash code/run.sh`（Docker 起 mysql:8.0，见 README） | 一个事务的 binlog 事件序列、四个 LSN、双 1 与 `rows_examined` |
| [44.27 表空间与在线 DDL](../../v2/L4-组件与技术/44-数据库/44.27-InnoDB表空间与在线DDL.md) | [`44.27-mysql-space/`](44.27-mysql-space/README.md) | `bash code/run.sh`（Docker 起 mysql:8.0，见 README） | 页空洞与 `OPTIMIZE` 回收、`ALGORITHM=INSTANT/INPLACE` 边界、分区裁剪、复制一张表的四条路 |
| [44.28 慢 SQL 案例集](../../v2/L4-组件与技术/44-数据库/44.28-MySQL慢SQL案例集.md) | [`44.28-mysql-slowsql/`](44.28-mysql-slowsql/README.md) | `go run principle/main.go`；`bash code/run.sh`；远程只写不删见 README | 隐式转换、函数包列、前缀索引区分度、`count` 四写法、`ORDER BY` 落盘、随机消息、undo 版本链回放 |
| [44.29 临时表与内存表：用户临时表、内部临时表、Memory 引擎](../../v2/L4-组件与技术/44-数据库/44.29-临时表与Memory引擎.md) | [`44.29-mysql-temptable/`](44.29-mysql-temptable/README.md) | `bash code/run.sh`（Docker 起 mysql:8.0，见 README） | 临时表重名与 `table_def_key`、内部临时表落盘、Memory 定长浪费与重启丢数据 |
| [44.6 数据设计：关系模型与范式](../../v2/L4-组件与技术/44-数据库/44.6-关系模型与范式.md) | [`44.6-normalization-forms/`](44.6-normalization-forms/README.md) | `cd principle && go run main.go`；`bash production/run.sh <host>`（Docker 起 mysql:8.0.46，见 README） | Go 属性闭包判 1NF/2NF/3NF/BCNF；MySQL 复现四类异常、JOIN 仅慢约 2 倍、原文非法 DDL 报错 |
| [44.30 应急手册](../../v2/L4-组件与技术/44-数据库/44.30-MySQL应急手册.md) | [`44.30-mysql-emergency/`](44.30-mysql-emergency/README.md) | `cd principle && go run main.go`；`bash code/run.sh`（本机 Docker）；远程只写不删见 README | Go 原理版置位与检查点；MySQL 8.0.46 值班时间线、Rewriter 改写与 1644、hash join 对照、Sending to client 下 KILL QUERY 无效 |

| [7.3 Service 与 Ingress](../../v2/L0-运行时底座/7-容器编排/7.3-Service与Ingress.md) | `7.3-service-iptables/` | `kubectl apply -f web.yaml` 后 `iptables-save` 核对 | 3 Endpoint 对应 3 条 SEP 链 / 6 条规则 |
| [7.18 有状态应用实战](../../v2/L0-运行时底座/7-容器编排/7.18-有状态应用实战-MySQL主从.md) | `7.18-mysql-sts/` | `kubectl apply -f mysql-sts.yaml` | MySQL 8 主从、PVC、扩容 |
| [7.19 Informer 与控制器工程化](../../v2/L0-运行时底座/7-容器编排/7.19-Informer与控制器工程化.md) | `7.19-informer/` | `go test -v ./...`；`go run .` | WaitForCacheSync / AddRateLimited / Forget |
| [36.2 备份策略](../../v2/L3-质量属性/36-灾备/36.2-备份策略.md) | [`36.2-backup-strategy/`](36.2-backup-strategy/README.md) | `GO111MODULE=off go run principle/main.go`；`GO111MODULE=off go run production/main.go`（-dry-run / -verify=off 可退，见 README） | 四种策略 30.00/6.25/9.25/6.25 TiB 与 87.4/113.6 分钟的账；真 SQLite WAL 增量链断段后 audit=missing 且 err=<nil> |
| [36.7 演练与验证](../../v2/L3-质量属性/36-灾备/36.7-演练与验证.md) | [`36.7-drill-verification/`](36.7-drill-verification/README.md) | `GO111MODULE=off go run principle/main.go`；`GO111MODULE=off go run production/main.go <full\|no-new\|old-down-at-failback\|observe>` | 六段记分卡 1805s/1800s 未达标、决策 620s 占 34.3%、删审批→1325s 达标、收敛第 6 轮 2.3pp；真实 HTTP 服务切过去/切回来闭环、新机房未起与回切失败两条 ABORT、observe 可退 |
| [37.3 分片与分区](../../v2/L3-质量属性/37-扩展性/37.3-分片与分区.md) | [`37.3-sharding/`](37.3-sharding/README.md) | `cd principle && GO111MODULE=off go run main.go`；`cd production && GOFLAGS=-mod=mod go run .`（MySQL 8.0.46 容器，见 README） | 取模/一致性哈希搬家比例、虚拟节点均匀度、跨片分页放大；真库分区裁剪、两库路由、双写失败与回退 |
| [37.7 扩展瓶颈识别](../../v2/L3-质量属性/37-扩展性/37.7-扩展瓶颈识别.md) | [`37.7-bottleneck/`](37.7-bottleneck/README.md) | `go run ./principle/mini`；`go run ./principle/full`；`DB_SLOTS=8/16 go run ./production` | 三层容量与 db ρ（1473→1520 QPS，+3.2%）、Erlang-C 的 P99 100→63ms；真实 HTTP 服务的 429、错误率与降级可退 |
| [第 37 章 扩展性 · 概论](../../v2/L3-质量属性/37-扩展性/0-概论.md) | [`37.0-overview/`](37.0-overview/README.md) | `go run .` | 三把尺子：定瓶颈（网关×10 没动、数据×5 才涨）、阿姆达尔天花板（p=0.8 上限 5.00 倍）、拆单点（100→1000 QPS 后瓶颈转移） |
| [第 33 章 部署形态 · 概论](../../v2/L2-架构风格/33-部署形态/0-概论.md) | [`33.0-overview/`](33.0-overview/README.md) | `go run .` | 三笔账：粒度 47÷13.4=3.5 倍、失败域 8→12 副本冗余系数 1.50、距离 62 与 242 ms 差 180 ms（回源才兑现） |
| [33.6 BFF 与 API 组合](../../v2/L2-架构风格/33-部署形态/33.6-BFF与API组合.md) | [`33.6-bff/`](33.6-bff/README.md) | `go run .`；`cd production && go run .`；`DIRECT=1 go run .`（可退） | N×M 收敛算账（6×4→24→4、48→14.4KB、1200→230ms）；真实 HTTP 下游 + BFF 聚合裁剪、并行调用、超时/500 两条降级、可退 503 |
| [30.2 服务粒度](../../v2/L2-架构风格/30-微服务/30.2-服务粒度.md) | [`30.2-service-granularity/`](30.2-service-granularity/README.md) | `go run ./principle`；`go run ./production -mode serial\|fanout\|merge`；`-fail-service 4` / `-optional 4` / `-slow-service 5 -timeout-ms 100` | `p^n` 与 `s×t` 手算（8 服务月停机 344.4 分钟）、50/51/53/149ms；真 HTTP 三种路径 n/s、500 与超时两条失败路径、可退 optional |
| [30.3 分布式单体反模式](../../v2/L2-架构风格/30-微服务/30.3-分布式单体反模式.md) | [`30.3-distributed-monolith/`](30.3-distributed-monolith/README.md) | `cd principle && go run main.go`；`go build -o lab303 ./production` 后 `-mode release\|shared-write\|dry-run`，`-fail-service pricing` / 错 DSN 两条失败路径 | 锁步率 1.00/1.00/0.67、3 跳、3 张共享表；真 HTTP + MySQL 8.0.46 联合发布、500 自动回滚（rc=3）、共享表覆盖、connection refused（rc=2）、dry-run 零投递 |
| [33.3 Serverless / FaaS](../../v2/L2-架构风格/33-部署形态/33.3-Serverless与FaaS.md) | [`33.3-cold-start/`](33.3-cold-start/README.md) | `go run .`；`go run ./production` + `curl`（403/429 两条失败路径，见 README） | 冷启动概率手算与 7 档 λ 输出（0.001→54.88%/444.5ms）；本地真实 HTTP 复现冷/热、预热鉴权与并发上限；AWS SAM 云配置未验证（缺账号与 CLI） |
| [33.7 FaaS 的单实例并发度](../../v2/L2-架构风格/33-部署形态/33.7-FaaS单实例并发度.md) | [`33.7-faas-concurrency/`](33.7-faas-concurrency/README.md) | `go run .`；`sh queue/run.sh`（排队/延迟两条失败路径，见 README） | 5000 QPS 两曲线算术模型（IO 实例 1000→100、延迟不变；CPU 实例恒 1000、延迟 200→2000ms）；单机 channel 信号量复刻 containerConcurrency 硬限制 + Queue Proxy 排队；Knative YAML 结构校验通过、apply 未验证（缺集群） |

| [33.2 微服务部署](../../v2/L2-架构风格/33-部署形态/33.2-微服务部署.md) | [`33.2-capacity-accounting/`](33.2-capacity-accounting/README.md) | `go run .` | 三笔账：正常 1080、滚动 720、单 AZ 故障 720 判 9 副本不合格；反推 12 副本、每 AZ 4 个、maxUnavailable ≤ 4（33%）、冗余系数 1.50 |
| [33.5 边缘计算](../../v2/L2-架构风格/33-部署形态/33.5-边缘计算.md) | [`33.5-edge-latency/`](33.5-edge-latency/README.md) | `go run .` | 计算层 × 数据层有效延迟矩阵：数据在中心三层都 152ms（白搬）、在区域边缘只打平 62ms、在边缘边缘 22ms vs 中心 282ms；下沉收益 62→22ms |

| [30 章概论](../../v2/L2-架构风格/30-微服务/0-概论.md) | [`30.0-overview/`](30.0-overview/README.md) | `go run .`；`go vet ./...`（本机与远程 Linux 各一遍） | 三笔账：一次变更共库 5 个服务同发 / 数据独占只发 1 个；7 跳 p=0.999 可用性 0.993021、月停机 43.2→301.5 分钟、串行 7ms；1/2/4/100 个子系统 50/51/53/149ms，两平台逐字一致 |
| [30.4 服务治理](../../v2/L2-架构风格/30-微服务/30.4-服务治理.md) | [`30.4-governance/`](30.4-governance/README.md) | `cd principle && go run main.go`；生产版远程 `./gov -addr 127.0.0.1:56384 -seed` 后 `./gov -addr 127.0.0.1:56384`（-case=missing/-case=bad/-local-fallback 三条失败与可退，见 README） | 原理版 7 处偏离/4 处高/最坏 18 次调用；Redis 7.4.1 集中配置两次检测逐字一致，失败路径 rc=1/2、可退 rc=0 |
| [30.5 Service Mesh 与 Sidecar](../../v2/L2-架构风格/30-微服务/30.5-Service-Mesh与Sidecar.md) | [`30.5-sidecar-principle/`](30.5-sidecar-principle/README.md)、[`30.5-istio-inject/`](30.5-istio-inject/README.md) | `cd 30.5-sidecar-principle && go run .`；生产版 `cd 30.5-istio-inject && ./run.sh`（远程 Linux + k3s v1.37.3 + Istio 1.32.0） | 原理版 fast/flaky/slow 三路径：第 2 次尝试救回 flaky、slow 两次超时 503，本机 M1 与远程 Linux 状态码逐字一致；生产版 2/2 注入、attempt-count=3 与三条失败路径真实回显 |
| [30.7 跨服务查询与数据聚合](../../v2/L2-架构风格/30-微服务/30.7-跨服务查询与数据聚合.md) | [`30.7-cross-service-query/`](30.7-cross-service-query/README.md) | `go run ./principle`；生产版远程 `./xq -addr 127.0.0.1:56385 -mode seed` → `-mode query` → `-mode cursor -after 10`；`-mode stale/repair/dry`、`-mode badcursor`、`-addr 127.0.0.1:1` 为失败与可退（见 README） | 5 页命中率 100/20/0/0/0 与每页拉取 20→100 条；Redis 7.4.1 读模型同数、游标只取 11..20，投影落后待补 1 条 → 修复后 0 条，非法游标 rc=2、拒连 rc=1 |
| [30.8 服务路由](../../v2/L2-架构风格/30-微服务/30.8-服务路由.md) | [`30.8-service-routing/`](30.8-service-routing/README.md) | `cd principle && go run main.go`；生产版 `cd production && go run . -addr 127.0.0.1:56388 -seed` → `-hot`（热加载）；`-case=empty-right` / `-case=missing` / `-addr 127.0.0.1:1` / `-local-fallback` 为失败与可退（见 README） | 原理版纯 Go 跑六条规则语义（空右侧全禁、消费者不匹配不改集合、写规则用 !=）；Redis 7.4.1 配置中心热加载，三失败路径与本地兜底可退，逐字真实回显 | 
| [30.9 服务治理平台](../../v2/L2-架构风格/30-微服务/30.9-服务治理平台.md) | [`30.9-governance-platform/`](30.9-governance-platform/README.md) | `go run main.go`（本机 + 远程 Linux 1.24.5 各一遍）；生产版 `cd production && CONSUL_ADDR=http://127.0.0.1:18500 go run main.go write\|read\|log\|rollback`，Consul 1.20.5 容器，`-force` / 改 CONSUL_ADDR 演示可退与失败 | 1000→500、800→2000→3000→回滚 2000；生产版真实 403、CAS 冲突、connection refused、平台退出后 SDK 仍读到 800 |
| [30.10 微服务落地清单](../../v2/L2-架构风格/30-微服务/30.10-微服务落地清单.md) | [`30.10-landing-checklist/`](30.10-landing-checklist/README.md) | `go run ./principle`；生产版远程 `./check -addr 127.0.0.1:56384 -seed` → `-dry-run`，坏基线 `-prefix=luban3010:bad:`、拒连 `-addr 127.0.0.1:1`、缺键 `-prefix=luban3010:nope:` 为失败与可退 | 原理版 9 人/3 服务、n=5/s=4、5 项不通过；Redis 7.4.1 好基线 rc=0、坏基线 rc=2、拒连 rc=1、缺键 rc=2，回滚用 SET 幂等覆盖不删键 |

## 约定

- **`.cache` 只是草稿区**：探针、调参、临时输出放那里；**验证通过就提升到这里**，删掉 `.cache` 副本，补 README 与正文指针。验证成功还留在 `.cache` = 白测。
- **提升时固定四件事**：改 module 路径为 `github.com/shgopher/luban/tools/examples/<dir>`；把真实输出写进 README；本机重跑确认数字没变；在正文代码块后加一行指针。
- 每个示例是**独立 module**（Go 示例自带 `go.mod`），互不依赖；`go run .` 或 `go test` 一条命令可跑。非 Go 的示例（shell / Node）不强制 `go.mod`，以目录自包含、README 写清依赖与跑法为准。
- 每个目录一份 README：对应章节、跑法、期望输出、假设与浮动说明。
- 不提交二进制、`raw.txt` 之类的中间产物；输出写进 README 或正文。
- 正文只贴关键段，末尾一句「完整代码在 [tools/examples/<dir>/](<dir>/README.md)」，链接指到该目录的 README，不重复贴全文。
