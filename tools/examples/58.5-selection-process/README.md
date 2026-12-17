# 58.5-selection-process：技术选型流程（七道门门禁）

对应节：[58.5 技术选型流程：七道门](../../../v2/L5-工程效能/58-架构治理/58.5-技术选型流程.md)。

两件交付物都在：原理版回答「九道门怎么算、缺几天、能不能进决策会」，生产版回答「同一套规则怎么写成 OPA 策略、接进 CI、改坏了怎么退」。

## 跑法

环境：远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic，1 核 2G）+ Docker 29.10.2。

```bash
# 原理版：60 行 Go，只用标准库，不需要 go mod
docker run --rm -v "$PWD/principle":/work -w /work golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'

# 生产版：OPA 1.23.3 官方镜像（openpolicyagent/opa:1.23.3，约 96 MB）
cd production
bash run.sh        # opa version + 两份报告 + allow 判断 + opa test -v
bash failures.sh   # 失败路径：缺 budget 字段、豁免过期
bash rollback.sh   # 可退：改坏策略被测试拦下 → 从 gate.rego.bak 回滚
```

若本机 docker 拉不到镜像，先 `docker pull openpolicyagent/opa:1.23.3`；`golang:1.27.1-bookworm` 同理。脚本用 `$PWD` 挂进容器的 `/work`，文件权限需 644/755（OPA 容器不是 root 跑）。

## 真实输出

完整回显见 `raw/principle.txt`、`raw/production-run.txt`、`raw/production-failures.txt`、`raw/production-rollback.txt`、`raw/production-env.txt`。关键几行：

```text
# 原理版 principle/main.go（gofmt -l . 无输出）
== 选型门禁：消息队列选型（评估日 2026-12-17） ==
  PASS  问题定义（补 1 天） ... PASS  预算（补 1 天）
  结论：9 道门全过，允许进决策会

== 选型门禁：缓存中间件选型（评估日 2026-12-17） ==
  BLOCK 候选长名单（补 3 天） / BLOCK 否决项（补 2 天）
  PASS  法务与采购（补 5 天） ← 书面豁免至 2027-01-31
  BLOCK 退出计划（补 2 天）
  结论：3 道门未过，还差 7 个工作日（约 2 周），不能进决策会

# 生产版 run.sh（OPA 1.23.3，Build Commit 709b0ad6…）
两份报告与原理版逐字一致；good allow=true / bad allow=false
gate_test.rego: 7 条测试全过，PASS: 7/7
```

## 失败路径

```text
# 失败路径一：done 里漏填 budget（selection-missing.json）
  BLOCK 预算（补 1 天）
  结论：1 道门未过，还差 1 个工作日（约 1 周），不能进决策会

# 失败路径二：waivers 的到期日 2026-12-01 已过期（selection-expired.json）
  BLOCK 法务与采购（补 5 天）
  BLOCK 退出计划（补 2 天）
  结论：2 道门未过，还差 7 个工作日（约 2 周），不能进决策会
```

## 可退

`rollback.sh` 把 `gate.rego` 里 `candidates >= 3` 改成 `>= 1` 模拟「赶时间偷偷放宽门槛」：`opa test` 立刻 3 条 FAIL、PASS 4/7、退出码 2；从 `gate.rego.bak` 恢复后回到 PASS 7/7。线上回退同理：换回上一版 `gate.rego` 再跑一遍 `opa test`。

## 会漂的数

- `gates` 里的补齐天数（1、3、2、10、3、5、2、1、1）是示例估算，按团队历史改；原理版和生产版两处要一起改。
- 评估日写死在输入 JSON 和 `main.go` 里（`2026-12-17`），换日期要同时改两处，否则两层对不上。
- `opa test -v` 里的耗时（如 `88.89ms`）每台机器、每次跑都不同，正文只保留 PASS/FAIL 与条数。