# 40.5 变更成本 · 示例区

对应正文：[40.5 变更成本](../../v2/L3-质量属性/40-可维护性/40.5-变更成本.md)。

环境：`go version go1.27.1 darwin/arm64`。所有命令在 `tools/examples/40.5-change-cost/` 下执行；不需要网络、数据库、Docker。生产版的 `raw/changes.csv` 由本仓库真实 git 历史按 ISO 周聚合而来（303 次提交，47 周）。

## 跑法

```bash
cd tools/examples/40.5-change-cost

# 摊薄演示：c/B 手算三步（独立子目录，避免与原理版两个 main 冲突）
GO111MODULE=off go run ./principle/amortize

# 原理版：穷举最优批量 + 三档 k 敏感度
GO111MODULE=off go run ./principle

# 生产版：读真实变更流水，算批量分布 / 每变更成本 / 最优批量
go run ./production
go run ./production raw/changes.csv        # 等价：显式传路径

# 可退：换成自己的流水（不改代码）
go run ./production 你的流水.csv

# 失败路径：空表 / 非数字 / 缺列 / 文件不存在
go run ./production raw/empty.csv
go run ./production raw/bad.csv
go run ./production raw/short.csv
go run ./production raw/nope.csv
```

`GO111MODULE=off` 只用于原理版单文件（不依赖 go.mod）；生产版走本目录 `go.mod`。

## 真实输出

摊薄演示（`GO111MODULE=off go run ./principle/amortize`）：

```
B=1 时每变更摊 2000 元
B=5 时每变更摊 400 元
B=10 时每变更摊 200 元
```

原理版（`raw/principle.txt`，关键几行）：

```
【二】最优批量 B* = 5，每变更成本 2802 元；B=1 时 4100 元，省 32%
k          最优批量          每变更成本        B=64 成本 含义
0           400            255           1165 批量越大越省（没有最优，只有上限）
5000          5           2802           4793 存在极小点，超过就变贵
20000         2           3772          15676 存在极小点，超过就变贵
```

生产版（`raw/production.txt`）：

```
观测周数=47  总变更=303  每周变更数 min=1 中位=2 max=54 均值=6.4
批量B                 每变更成本 相对最优
1                    4100 贵 46%
2                    3178 贵 13%
54                   4587 贵 64%
最优批量 B*=5，每变更成本 2802 元
按均值批量 6（取整 6）发，每变更 2807 元
```

失败路径（`raw/fail-*.txt`）：

```
读取变更流水失败: raw/empty.csv 只有 1 行，至少需要表头 + 1 行数据
读取变更流水失败: 第 2 行的 changes="abc" 不是整数: strconv.Atoi: parsing "abc": invalid syntax
读取变更流水失败: 解析 CSV: record on line 2: wrong number of fields
读取变更流水失败: 打开 raw/nope.csv: open raw/nope.csv: no such file or directory
```

## 哪些数会漂

- `raw/changes.csv` 是本次仓库快照；仓库继续提交后重跑聚合，周数和批量分布会变。要复现本文的 `47 周 / 303 次 / min=1 中位=2 max=54`，用本目录已存的 CSV 即可。
- `c/p/C0/k` 是示例参数，不是任何团队的真实账。换参数后最优批量会变——这正是敏感度表要演示的。
- `k=0` 行的"最优批量 400"是搜索上限（程序里 `cap=400`），不是真实最优；该模型在 k=0 时单调递减，没有有限最优解。
- `exit status 1` 是 `go run` 对程序非零退出的提示，不是程序 bug；四条失败路径都是设计意图。
