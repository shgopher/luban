# 结构审计

- 节：666；章：87；概论：87；总字数：6,641,121
- README 目录：问题 42；目录缺节 0；目录多节 0
- 缺概论章：[]

## 问题类型统计

- h1_vs_index: 32  ['0.10', '0.11', '0.12', '0.13', '0.14', '0.15', '0.16', '0.4', '0.5', '0.6', '0.9', '34.1', '34.2', '34.3', '34.4', '34.5', '34.6', '34.7', '35.1', '35.10'] …
- link_broken: 7  ['0.9', '15.10', '15.12', '39.2', '39.4', '39.5', '39.6']
- orphan_table_row: 6  ['34.2', '34.2', '34.2', '34.2', '34.2', '34.2']
- yijuhua_multiline: 3  ['0.1', '0.2', '0.3']
- related_self_link: 2  ['0.8', '34.5']
- q_no_answer: 1  ['0.15']
- related_too_long: 1  ['0.16']

## README 目录问题

- {'type': 'toc_title_mismatch', 'num': '0.4', 'toc': '排序与 Top-K：先问 “要不要全序”', 'file': '首读卡点记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.5', 'toc': '算法思想：分治、贪心、DP、回溯的架构落点', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.6', 'toc': '概率与近似：布隆、Count-Min、HyperLogLog、采样', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.9', 'toc': '结构型 7 种：适配器、装饰器、代理、门面、组合、桥接、享元', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.10', 'toc': '行为型 11 种：策略、观察者、模板方法、责任链、状态、命令、迭代器、中介者、备忘录、访问者、解释器', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.11', 'toc': '原则优先于模式：SOLID 与 “组合优于继承” 的 Go 投影', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.12', 'toc': '过度设计与模式反模式：什么时候不该用模式', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.13', 'toc': '编程范式：Logic、Control 与 Data 的分离', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.14', 'toc': '文本处理范式：把格式从代码里赶出去', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.15', 'toc': '正则的代价：回溯、ReDoS 与可终止性', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '0.16', 'toc': '浮点数的位表示与近似算法：IEEE 754、直线近似、牛顿迭代', 'file': '审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '12.7', 'toc': '集中式与非集中式', 'file': '集中式与非集中式：控制面放在哪'}
- {'type': 'toc_title_mismatch', 'num': '21.13', 'toc': 'PBFT', 'file': 'PBFT：三阶段、视图切换与 `2f+1` 的用处'}
- {'type': 'toc_title_mismatch', 'num': '21.14', 'toc': 'PoW 与中本聪共识', 'file': 'PoW 与中本聪共识：用算力给投票权定价'}
- {'type': 'toc_title_mismatch', 'num': '22.6', 'toc': '拜占庭将军问题', 'file': '拜占庭将军问题：3f+1 是怎么来的'}
- {'type': 'toc_title_mismatch', 'num': '30.10', 'toc': '微服务落地清单 (方法篇 + 基础设施篇)', 'file': '微服务落地清单'}
- {'type': 'toc_title_mismatch', 'num': '34.1', 'toc': '性能指标：延迟、吞吐、P99', 'file': '性能指标 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '34.2', 'toc': '性能建模：利特尔法则、排队论', 'file': '性能建模 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '34.3', 'toc': '性能分析方法：火焰图、pprof、perf', 'file': '/ 15.9 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '34.4', 'toc': '优化手段：缓存 / 异步 / 批处理 / 池化 / 索引 / 并发', 'file': '优化手段 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '34.5', 'toc': '性能测试与负载模型：负载模型、压测类型、拐点', 'file': '性能测试与负载模型 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '34.6', 'toc': '性能反模式：局部合理，系统性错', 'file': '性能反模式 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '34.7', 'toc': '多级分流：透明多级分流', 'file': '多级分流 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '35.1', 'toc': '可用性定义与 9 的换算', 'file': '可用性定义与 9 的换算 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '35.2', 'toc': 'SLA / SLO / SLI / 错误预算', 'file': 'SLA / SLO / SLI / 错误预算 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '35.3', 'toc': '冗余：主备 / 双活 / 多活', 'file': '冗余 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '35.5', 'toc': '超时、重试与退避', 'file': '超时、重试与退避 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '35.6', 'toc': '熔断与降级：请求路径上的两道闸', 'file': '熔断与降级 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '35.8', 'toc': '故障隔离：线程 / 进程 / 资源 / 集群', 'file': '故障隔离 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '35.9', 'toc': '自动切换与故障恢复：检测 / 判决 / 执行 / 收敛', 'file': '自动切换与故障恢复'}
- {'type': 'toc_title_mismatch', 'num': '35.10', 'toc': 'FMEA：故障模式与影响分析', 'file': 'FMEA（故障模式与影响分析）'}
- {'type': 'toc_title_mismatch', 'num': '36.3', 'toc': '冷备 / 温备 / 热备', 'file': '冷备 / 温备 / 热备 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '37.1', 'toc': '垂直扩展与水平扩展', 'file': '垂直扩展与水平扩展 · 审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '37.9', 'toc': '单点与拆分', 'file': '单点与拆分 (高并发的第一性原理)'}
- {'type': 'toc_title_mismatch', 'num': '38.2', 'toc': '认证：Session / JWT / OAuth2 / OIDC', 'file': '认证：审阅与改造记录（2026-12）'}
- {'type': 'toc_title_mismatch', 'num': '41.1', 'toc': '缓存模式：旁路 / 读穿 / 写穿 / 写回', 'file': '缓存模式 (旁路 / 读穿 / 写穿 / 写回)'}
- {'type': 'toc_title_mismatch', 'num': '41.2', 'toc': '本地缓存与分布式缓存：本地缓存 / 分布式缓存 / 两级缓存', 'file': '本地缓存与分布式缓存'}
- {'type': 'toc_title_mismatch', 'num': '59.6', 'toc': '度量体系与数据平台', 'file': 'Apache Superset 远程部署验证（真实执行）'}
- {'type': 'toc_title_mismatch', 'num': '82.6', 'toc': '互联网系统参考架构：六层 + 平台，与怎么裁剪', 'file': '互联网系统参考架构'}
- {'type': 'toc_title_mismatch', 'num': '83.8', 'toc': '架构的定义与 4R 视图 (Rank / Role / Relation / Rule)', 'file': '架构的定义与 4R 视图'}
- {'type': 'toc_title_mismatch', 'num': '83.9', 'toc': '六类架构图的分工与画法 (业务 / 客户端前端 / 系统 / 应用 / 部署 / 序列)', 'file': '六类架构图的分工与画法'}
- {'type': 'toc_title_mismatch', 'num': '84.11', 'toc': '从零设计限流框架：分析 → 设计 → 实现', 'file': '从零设计一个限流框架：分析 → 设计 → 实现'}

## 每节问题明细

- 0.1 复杂度分析：把 “快慢” 变成可谈判的数 〔16332字〕 — yijuhua_multiline
- 0.10 行为型 11 种：策略、观察者、模板方法、责任链、状态、命令、迭代器、中介者、备忘录、访问者、解释器 〔26308字〕 — h1_vs_index
- 0.11 原则优先于模式：SOLID 与「组合优于继承」在 Go 里怎么落地 〔19910字〕 — h1_vs_index
- 0.12 过度设计与模式反模式：什么时候不该用模式 〔15956字〕 — h1_vs_index
- 0.13 编程范式：Logic、Control 与 Data 的分离 〔26287字〕 — h1_vs_index
- 0.14 文本处理范式：把格式从代码里赶出去 〔19989字〕 — h1_vs_index
- 0.15 正则的代价：回溯、ReDoS 与可终止性 〔22670字〕 — q_no_answer；h1_vs_index
- 0.16 浮点数的位表示与近似算法：IEEE 754、直线近似、牛顿迭代 〔18366字〕 — related_too_long；h1_vs_index
- 0.2 数据结构选型：数组、链表、哈希、树、堆、跳表 〔24532字〕 — yijuhua_multiline
- 0.3 查找与索引：二分、B+ 树、LSM、跳表、倒排 〔19772字〕 — yijuhua_multiline
- 0.4 排序与 Top-K：先问 “要不要全序” 〔30454字〕 — h1_vs_index
- 0.5 算法思想：分治、贪心、DP、回溯的架构落点 〔30540字〕 — h1_vs_index
- 0.6 概率与近似：布隆、Count-Min、HyperLogLog、采样 〔26070字〕 — h1_vs_index
- 0.8 创建型 5 种：单例、工厂、建造者、原型、依赖注入 〔23347字〕 — related_self_link
- 0.9 结构型 7 种：适配器、装饰器、代理、门面、组合、桥接、享元 〔26087字〕 — link_broken@181:h；h1_vs_index
- 15.10 给新时代的 Go 编程 〔16401字〕 — link_broken@53:err
- 15.12 Go 语义陷阱：编译器不报的 11 个错 〔13832字〕 — link_broken@279:err
- 34.1 性能指标：延迟、吞吐、P99 〔15213字〕 — h1_vs_index
- 34.2 性能建模：利特尔法则、排队论 〔25017字〕 — orphan_table_row@350:|---|---|---|---|；| 0.50 | 2.0×Ws | 9.2×Ws | 13.8×Ws ；| 0.70 | 3.3×Ws | 15.4×Ws | 23.0×Ws；h1_vs_index
- 34.3 性能分析方法：火焰图、pprof、perf 〔16793字〕 — h1_vs_index
- 34.4 优化手段：缓存 / 异步 / 批处理 / 池化 / 索引 / 并发 〔27342字〕 — h1_vs_index
- 34.5 性能测试与负载模型：负载模型、压测类型、拐点 〔22340字〕 — related_self_link；h1_vs_index
- 34.6 性能反模式：局部合理，系统性错 〔26045字〕 — h1_vs_index
- 34.7 多级分流：透明多级分流 〔22108字〕 — h1_vs_index
- 35.1 可用性定义与 9 的换算 〔17245字〕 — h1_vs_index
- 35.10 FMEA：故障模式与影响分析 〔18438字〕 — h1_vs_index
- 35.2 SLA / SLO / SLI / 错误预算 〔21516字〕 — h1_vs_index
- 35.3 冗余：主备 / 双活 / 多活 〔25122字〕 — h1_vs_index
- 35.5 超时、重试与退避：重试是乘法、超时是预算 〔20051字〕 — h1_vs_index
- 35.6 熔断与降级：请求路径上的两道闸 〔25416字〕 — h1_vs_index
- 35.8 故障隔离：线程 / 进程 / 资源 / 集群 〔25493字〕 — h1_vs_index
- 35.9 自动切换与故障恢复：检测、判决、执行、收敛 〔28239字〕 — h1_vs_index
- 36.3 冷备 / 温备 / 热备 〔18531字〕 — h1_vs_index
- 37.1 垂直扩展与水平扩展 〔18553字〕 — h1_vs_index
- 38.2 认证：Session / JWT / OAuth2 / OIDC 〔23966字〕 — h1_vs_index
- 39.2 容量规划 〔13730字〕 — link_broken@140:../../../tools/examples/39-cost-mod
- 39.4 弹性与预留实例 〔11465字〕 — link_broken@169:../../../tools/examples/39-cost-mod
- 39.5 FinOps 与账单治理 〔12343字〕 — link_broken@225:../../../tools/examples/39-cost-mod
- 39.6 成本驱动的架构决策 〔13330字〕 — link_broken@188:../../../tools/examples/39-cost-mod
- 41.1 缓存模式：旁路 / 读穿 / 写穿 / 写回 〔22936字〕 — h1_vs_index
- 41.2 本地缓存与分布式缓存：本地缓存 / 分布式缓存 / 两级缓存 〔15775字〕 — h1_vs_index
- 59.6 度量体系与数据平台 〔10615字〕 — h1_vs_index
