# 2.3 价值链与核心域识别 · 示例区

对应节：[2.3 价值链与核心域识别](../../../v2/需求/2-业务与领域建模/2.3-价值链与核心域识别.md)。

两层演示，同一套三维判据（差异化 / 变更 / 合规各 0–2 分，总分 ≥4 自建、2–3 混合、≤1 买）：

- `principle/main.go`：纯标准库，写死九项能力，`go run .` 直接跑。先算总分再对照部门申报，打印冲突信号。输入固定 → 手算表 → 真实输出三处对齐。
- `production/main.go`：读真实 CSV 评分卡 + sha256 锁的门禁。三种模式 `report`（打印判定）/ `gate`（冲突则非零退出）/ `seal`（改完卡重新封存锁，供回滚）。四条路径：正常放行 exit 0、申报与判据冲突 exit 1、CSV 行非法 exit 2、锁不匹配 exit 3；最后一条回滚路径（把 HR 申报从「自建」改为「买」→ 重新封存 → gate 放行 exit 0）。

## 跑法

一键跑齐（`go run` 会把子程序退出码包成 1，取真实退出码需先 `go build`，`run.sh` 已处理）：

```bash
sh run.sh
```

分开跑：

```bash
cd principle && go run .                                        # 原理版
cd production
go build -o vc .
./vc -csv scorecard.csv -lock scorecard.sha256 -mode report     # 打印判定
./vc -csv scorecard.csv -lock scorecard.sha256 -mode gate       # exit 1（HR 冲突）
./vc -csv scorecard-tampered.csv -lock scorecard.sha256 -mode gate  # exit 3（锁不匹配）
./vc -csv scorecard-badrow.csv -lock scorecard.sha256 -mode gate    # exit 2（需先 seal 该卡）
# 回滚：cp scorecard-fixed.csv active.csv → seal → gate（exit 0）
```

## 真实输出

- `raw/local-native.txt`：macOS / go1.27.1 / darwin-arm64，本地原生。
- `raw/remote-native.txt`：远程 Ubuntu 24.04.1 / go1.24.5 / linux-amd64，原生。
- `raw/remote-docker.txt`：远程 Docker 29.10.2 / `alpine:3.20`，静态二进制 `--rm` 容器挂载运行。

三处的九行判定、分布（自建 3 / 混合 3 / 买 3）、冲突信号 1，以及四条退出码（0/1/2/3）与回滚放行逐字一致；`remote-native.txt` 与 `local-native.txt` 除环境两行外逐字相同。`remote-docker.txt` 中「门禁拒绝」一行因 stderr/stdout 合流顺序不同而位置略移，内容一致。

## 浮动说明

- 分数是示例输入，不是真实公司评分；分布 3/3/3 是构造出来便于手算核对的。
- sha256 锁锁的是 CSV 字节；改一个字符（本例 HR 合规 1→2）就哈希失配，这是门禁能发现「判定被偷偷改过」的原因。
- 生产版故意让 `scorecard.csv` 带一条冲突（HR 申报「自建」但判据算「买」），用来演示 `gate` 会拦；`scorecard-fixed.csv` 是修正后的对照，用于回滚演示。
- 容器用 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build` 产出静态二进制，挂进 `alpine:3.20` 只读运行；临时目录与容器用后即删。
