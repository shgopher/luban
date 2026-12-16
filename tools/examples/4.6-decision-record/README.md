# 4.6 决策框架与决策记录：可运行示例

对应节：[4.6 决策框架与决策记录](../../v2/需求/4-技术决策与ROI/4.6-决策框架与决策记录.md)

两层演示：

- **原理版** `principle/main.go`：5 条固定决策，纯标准库，把「可逆门判据 + 唯一 D + 失效条件」折成一个判定，回答「框架怎么动」。
- **生产版** `production/main.go` + `production/ledger/*.dec`：一个真正的台账门禁，读目录里的决策条目，逐条查门类型、D/A 人数、失效条件、状态机链接，违规 `exit 1`。回答「怎么上线、怎么拦人、怎么退」。

## 跑法

```bash
# 原理版
cd principle && GO111MODULE=off go run main.go

# 生产版：两种夹具
cd production
GO111MODULE=off go run main.go ledger/bad   # 4 处违规 -> exit 1
GO111MODULE=off go run main.go ledger/good  # 全部合法 -> exit 0
```

远程复跑（用户指定优先远程 + 远程 Docker，已在本机 go1.27.1、远程 Ubuntu24.04.1/go1.24.5 原生、远程 `alpine:3.20` 容器跑通）：

```bash
scp -r principle production root@189.24.91.75:/root/luban46-20261216/
ssh root@189.24.91.75 'bash -s' < run-remote.sh
```

## 真实输出

| 文件 | 内容 |
|---|---|
| `raw/local-principle.txt` | 本机原理版输出 |
| `raw/local-gate-good.txt` | 本机门禁 good 夹具（exit 0） |
| `raw/local-gate-bad.txt` | 本机门禁 bad 夹具（exit 1） |
| `raw/remote-all.txt` | 远程原生 + 远程 alpine:3.20 容器全量回显（含 env / 原理版 / 门禁两种夹具） |
| `raw/remote-git-rollback.txt` | 远程 Git 三步往返：坏条目 REJECT → 修好 PASS → `git revert` 又变回 REJECT |

三端原理版输出 sha1 一致：`a489696291faada4043fbc3200b6c6565159a166`。

## 边界

- 门禁用标准库手解析固定的 `key: value` 结构，字段一复杂要换 `gopkg.in/yaml.v3` 并补 schema 校验。
- 示例里的门类型、人数上限、失效条件是**构造数据**，用来演示判定怎么走；真实团队的阈值（撤回几天算双向门）要按自己的发布与回滚能力定。
- 「选主数据库」「单表 10 亿行」「P99 200ms」是示例标题与示例失效条件，不是实测的生产指标。
- 远程只在自建目录 `/root/luban46-20261216/` 内创建文件与 `gitrepo`，未删远程任何既有内容。
