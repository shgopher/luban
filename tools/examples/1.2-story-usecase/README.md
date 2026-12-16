# 1.2 用户故事与用例 · 示例区

对应章节：[1.2 用户故事与用例](../../../v2/需求/1-需求工程/1.2-用户故事与用例.md)。

两层演示：原理版把两张卡片和一次「连点两次提交」的分支走完，手算就能对；生产版是可直接挂进 CI 的门禁，读真实 TSV 清单和 Gherkin 验收特征，给出可判定的退出码。

## 跑法

```bash
# 原理版：固定输入，输出确定
cd principle && GO111MODULE=off go run . && cd ..

# 生产版：编译后跑二进制（go run 会把子程序退出码包成 1）
cd production
GO111MODULE=off go build -o /tmp/luban12-gate .
/tmp/luban12-gate                                      # 合格清单 → GATE_EXIT=0
/tmp/luban12-gate -stories bad-role.tsv                # 角色写成“用户” → GATE_EXIT=2
/tmp/luban12-gate -stories bad-value.tsv               # 缺价值段 → GATE_EXIT=2
/tmp/luban12-gate -cases bad-cases.tsv                 # 备选流/异常流为 0 → GATE_EXIT=4
/tmp/luban12-gate -stories bad-negative.tsv            # AC 缺反例场景 → GATE_EXIT=3
/tmp/luban12-gate -stories bad-value.tsv -dry-run      # 可退：只告警不卡口 → GATE_EXIT=0
/tmp/luban12-gate -stories nope.tsv                    # 读文件失败 → GATE_EXIT=5
```

前置：Go 1.21+（实测本机 go1.27.1/darwin、远程 Ubuntu 24.04.1 go1.24.5）。生产版纯标准库，只读当前目录的 TSV / `.feature` 文件，不连外部服务。TSV 允许带 Excel 常见 BOM，门禁会剥掉表头的 BOM。

远程一键复跑（先 `scp` 本目录文件到 `/root/luban12-20261216/`）：

```bash
ssh root@<host> 'bash -s' < raw/run-remote.sh
```

## 真实输出

原理版（本机与远程原生、远程 Docker 逐字一致）：

```
卡片 角色=用户 价值="" 判定=砍
卡片 角色=月末对账的财务专员 价值="导入财务系统，免抄 3000 行" 判定=留
对话后 正例AC=1 反例AC=1 可测=是
提交订单 主流程=5步 备选流=1条 异常流=2条
无幂等分支 连点2次: 订单=2 库存锁=2
有幂等分支 连点2次: 订单=1 库存锁=1
```

生产版合格路径（退出码来自编译后的二进制）：

```
STORY_FILE=stories.tsv SHA256_12=4cc5e4fff053
CASE_FILE=cases.tsv SHA256_12=73d5d1c5368e
STORY[S1] ROLE=已下单未支付的买家 VALUE=把占用的库存释放给其他买家
FEATURE=order_cancel.feature GIVEN=2 WHEN=2 THEN=2 NEGATIVE=1
CASE[提交订单] MAIN=5 ALT=1 EXC=2 POST=订单已创建且库存已锁定
STORIES=1 CASES=1
GATE_EXIT=0 REASON=PASS
```

失败路径摘要：

| 输入 | 关键回显 | GATE_EXIT |
|---|---|---|
| `bad-role.tsv` | `REASON=WEAK_ROLE` | 2 |
| `bad-value.tsv` | `REASON=WEAK_VALUE` | 2 |
| `bad-negative.tsv` | `REASON=AC_NO_NEGATIVE` | 3 |
| `bad-cases.tsv` | `REASON=NO_BRANCH_OWNER` | 4 |
| `bad-value.tsv -dry-run` | `WOULD_EXIT=2 ... ACTUAL_EXIT=0` | 0 |
| `nope.tsv` | `REASON=READ_ERROR` | 5 |

完整回显：`raw/remote-all.txt`（远程原生 + 远程 Docker `alpine:3.20`）、`raw/local-principle.txt`、`raw/local-gate.txt`。

## 假设与浮动说明

- 所有输入都是固定夹具，没有随机数、时间戳或网络调用；同一份文件三端逐字一致。
- `SHA256_12` 只取文件摘要前 12 个十六进制字符，用来证明「检查的就是这份文件」，不是安全签名。
- 「角色不能写成用户」「必须有反例场景」「备选流与异常流都不能为 0」是这套门禁的团队策略，不是行业标准；改策略要改 `main.go` 并重跑。
- `bad-*.tsv` / `bad-*.feature` 是故意写坏的回归夹具，不是给生产用的清单。
- `-dry-run` 是过渡手段：门禁刚上线时先告警不卡口，清单补齐后再去掉参数转为硬门禁。
- 远程只创建 `/root/luban12-20261216/`、两个静态二进制和 `--rm` 容器；远程既有的 `luban32-redis`、`luban34-pg` 等容器与其它会话的自建容器一概未动，也未删除远程任何既有内容。口令未使用、未落盘，全程公钥 BatchMode。
