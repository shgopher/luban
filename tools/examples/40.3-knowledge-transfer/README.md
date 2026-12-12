# 40.3 文档与知识传递 · 示例区

对应正文：[40.3 文档与知识传递](../../v2/L3-质量属性/40-可维护性/40.3-文档与知识传递.md)。

环境：`go version go1.27.1 darwin/arm64`、`git version 2.56.0`。所有命令在本目录的上两层（仓库根）或本目录执行；不需要任何网络或外部服务。生产版只读 `git log`，不写仓库。

## 跑法

```bash
cd tools/examples/40.3-knowledge-transfer

# 原理版：手工填的“模块 × 作者行数”，算 HHI / bus factor / 单点模块 / 时间账
GO111MODULE=off go run principle/main.go

# 生产版 1：从真实 git 历史量本书仓库的知识集中度（只看 v2/ 目录）
cd /path/to/luban
go run tools/examples/40.3-knowledge-transfer/production/main.go . v2/

# 失败路径 1：对一个不是 git 仓库的目录跑
go run tools/examples/40.3-knowledge-transfer/production/main.go /tmp v2/

# 失败路径 2：对一个有 .git 但没有任何提交的仓库跑
go run tools/examples/40.3-knowledge-transfer/production/main.go /tmp/luban403-empty
```

## 真实输出

原理版（`raw/principle.txt`，节选）：

```text
【一】每个模块的第一责任人占比与 HHI
模块          总行数      第一人       占比      HHI
订单        10500        A    76.2%     0.62
支付         7000        A    85.7%     0.76
结算         5000        B   100.0%     1.00
库存         5500        C    72.7%     0.60
网关         4200        D    71.4%     0.56
报表         2500        E   100.0%     1.00

【二】抽掉贡献最大的前 k 个人，还剩几个模块有人能维护（共 6 个）
抽掉 1 人（[A]）：剩 6/6 可维护，失去 []
抽掉 2 人（[A B]）：剩 4/6 可维护，失去 [订单 结算]
抽掉 3 人（[A B C]）：剩 3/6 可维护，失去 [订单 支付 结算]

【三】单点模块：第一人占比 ≥ 80%
  支付     第一人占 85.7%
  结算     第一人占 100.0%
  报表     第一人占 100.0%
单点模块 3/6 个，承载 14500/34700 行 = 41.8% 的代码

【四】一个新人前 12 周被阻塞的等待（假设：每周 5 问、每问等 4 小时）
等待总时长 240 小时

【五】补一个模块的文档：1 个新人的时间账
投入 16 小时，省 120 小时，净 +104 小时；盈亏平衡需要 0.13 个新人
```

生产版（`raw/production-v2.txt`，本书仓库 2026-12-13 的真实回显，节选）：

```text
仓库：.  前缀："v2/"  模块数：10

【一】每个模块的第一贡献者占比与 HHI（代理 = 增删行数）
模块                                  增删行 第一人              占比      HHI
v2/L0-运行时底座                       32483 shgopher     100.0%     1.00
v2/L1-分布式原理                       19987 shgopher     100.0%     1.00
v2/L2-架构风格                        13862 shgopher     100.0%     1.00
v2/L3-质量属性                        34373 shgopher     100.0%     1.00
v2/L4-组件与技术                      143648 shgopher     100.0%     1.00
v2/L5-工程效能                        19350 shgopher     100.0%     1.00
v2/内功                             22277 shgopher     100.0%     1.00
v2/组织                              7444 shgopher     100.0%     1.00
v2/附录                              9535 shgopher     100.0%     1.00
v2/需求                              5251 shgopher     100.0%     1.00

【二】抽掉贡献最大的前 k 人，还剩几个模块有人能维护
抽掉 1 人（shgopher）：剩 0/10 可维护

【三】单点模块（第一人占比 ≥ 80%）
单点模块 10/10 个
```

失败路径 1（`raw/fail-notgit.txt`）：

```text
fatal: not a git repository (or any of the parent directories): .git
git log 失败：exit status 128
exit status 1
```

失败路径 2（`raw/fail-emptyrepo.txt`）：

```text
fatal: your current branch 'master' does not have any commits yet
git log 失败：exit status 128
exit status 1
```

## 会漂的数

- 生产版的「增删行」和作者占比取自 `git log --numstat`，随仓库提交变化；每次重跑数字会涨。正文引用的是 2026-12-13 的快照，**不要把快照当当前值**。
- 原理版的六个模块数据是手工示例，固定不变；时间账的 5 问/周、4 小时/问、16 小时/模块是**待代入的假设**，不是实测，正文已标注。
- 生产版把「增删行数」当知识权重的代理；它量的是「谁写过」，不是「谁现在能维护」，正文有边界说明。
- 「跳过 N 个只有二进制文件的模块」的 N 会随仓库里二进制文件数量变化（stderr 输出）。
