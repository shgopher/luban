# 51.2 代码评审：示例区

对应 [51.2 代码评审](../../../v2/L5-工程效能/51-版本与协作/51.2-代码评审.md)。

## 跑法

```sh
sh run.sh /tmp/luban512-review       # 原理版 + 生产版六场景
sh git-flow.sh /tmp/luban512-gitflow # 两轮评审的 range-diff 与 fixup 折叠
```

前置：Go 1.24+、git 2.19+（`range-diff` 需要）。原理版 `principle/main.go` 纯标准库；生产版 `production/main.go` 依赖系统 git。`run.sh` 用 `go build` 编译后跑二进制，保证取到真实退出码（`go run` 会把非零退出码包成 1）。

## 真实输出

- `raw/local-native.txt`：本机 macOS / Go 1.27.1 / git 2.56.0。
- `raw/remote-native.txt`：远程 Ubuntu 24.04.1 / Go 1.24.5 / git 2.43.0。
- `raw/remote-docker.txt`：远程 Docker `golang:1.24-alpine` / Go 1.24.13 / git 2.52.1（`apk add git`）；除首行 `git version` 外与另两份逐字一致。
- `raw/git-flow-local.txt`、`raw/git-flow-remote-native.txt`、`raw/git-flow-remote-docker.txt`：第二轮评审的真实 git 回显（哈希因提交时间而变，结构一致）。

## 生产版退出码

| 码 | 含义 |
|---|---|
| 0 | 尺寸 / 历史 / 属主 / CI 四项全过 |
| 2 | 改动行数超过上限（默认 400） |
| 3 | 历史里有未折叠的 `fixup!` |
| 4 | 属主未批准，或读不到 `review-state.json` |
| 5 | CI 状态不是 `success` |
| 6 | git 命令执行失败 |

## 浮动说明

- `range-diff` 与 `git log` 里的提交哈希由提交内容 + 时间决定，三次运行必然不同；`=` / `<` / `>` / 新增提交的结构一致。
- 排队等待的数字由 λ、PR 行数、评审能力三个输入决定，输入不变则输出不变。
- 容器里 git 版本与宿主机不同，这是唯一的环境差异行。
