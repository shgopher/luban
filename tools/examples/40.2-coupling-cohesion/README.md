# 40.2 耦合与内聚度量：可运行示例

对应节：[40.2 耦合与内聚度量](../../../../v2/L3-质量属性/40-可维护性/40.2-耦合与内聚度量.md)

**跑法**（仓库里有 Go 1.27 即可，不需要数据库、不需要网络）：

```sh
cd tools/examples/40.2-coupling-cohesion
go run ./principle                                   # LCOM4 并查集：三个类的分量
go run ./production -in raw/sample.tsv -max-files 0  # 构造样本：复现正文 4 对文件
go run ./production -in raw/batch.tsv  -max-files 0  # 批量提交：66 对全是假耦合
go run ./production -in raw/batch.tsv  -max-files 10 # 剔除 >10 文件的提交后信号归零
sh setup.sh v2                                       # 在本仓库现场导出 commits.tsv
go run ./production -in commits.tsv -max-files 10 -min-n 2 -top 8
```

**复现什么：**

1. `principle/`：LCOM4 的并查集实现。给定方法—字段、方法—方法两条边，连通分量数就是 LCOM4。`Account=2`、`OrderService=2`（关掉调用边变 3）、`RetryPolicy=1`。
2. `production/`：变更耦合计数。从 `commits.tsv` 数文件对的同改次数、support、两个方向的置信度。
3. `raw/sample.tsv`：按正文算例构造的 300 次提交，四对文件的 `n` / 置信度与正文表格一致（18/24/27、11/15/13、7/9/12、4/30/4）。
4. `raw/batch.tsv`：5 次各含 12 个文件的批量提交。不剔除时 66 对全部 `conf=1.00`；`max-files=10` 后全部归零。
5. `raw/repo-filtered.txt`：在本书仓库现场跑的真实结果（2026-12-13；`git rev-list --count HEAD` = 303，`v2/` 目录 140 次提交，其中 49 次超 10 文件被剔除，剩 73 次、942 对、同改 ≥5 为 0）。

**目录说明：**

- `principle/main.go`：与正文内嵌的 LCOM4 程序同一份。
- `production/main.go`：读提交列表、数文件对、按 `n` 排序输出。
- `setup.sh`：把任意 git 仓库导出成 `commits.tsv`（每行一个提交，制表符分隔文件）。
- `raw/`：真实回显（`lcom4.txt`、`changed-coupling.txt`、`repo-filtered.txt`、`repo-raw.txt`、`repo-counts.txt`）与输入样本（`sample.tsv`、`batch.tsv`）。

**会漂的数：**

- 真实仓库的结果随提交历史变化；正文给的是 2026-12-13 的快照，读者重跑数字必然不同，按同一方法解读即可。
- `sample.tsv` / `batch.tsv` 是固定构造，重跑数字不变。
- `go run` 首次编译耗时不计入任何结论。
