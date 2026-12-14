# 28.3 服务契约设计：可复跑的门禁示例

对应正文：[28.3 服务契约设计](../../../v2/L2-架构风格/28-面向服务与集成/28.3-服务契约设计.md)。

这里放两份程序：原理版自己算「删字段 / 改类型 / 加可选」；生产版调用真实的 `oasdiff breaking`，把退出码变成 CI 能判的门禁。两份都只用 Go 标准库（`oasdiff` 本身是 Go 写的命令行工具）。

## 环境与前置

| 项 | 本机 | 远程 Linux |
|---|---|---|
| 系统 | macOS（darwin/arm64） | Ubuntu 24.04.1（linux/amd64） |
| Go | go1.27.1 | go1.24.5 |
| oasdiff | v1.43.0（`/Users/shgopher/go/bin/oasdiff`） | v1.43.0（`/root/luban283-bin/oasdiff`，由 `go install github.com/oasdiff/oasdiff@v1.43.0` 安装） |

安装生产版依赖（版本钉死，别用 `*@latest`）：

```bash
go install github.com/oasdiff/oasdiff@v1.43.0
oasdiff --version          # oasdiff version 1.43.0
```

远程安装时 Go 1.24.5 会自动切换到 go1.26.12 工具链编译，这是模块声明的要求；装好后二进制本身不再依赖该工具链。

## 跑法

```bash
cd tools/examples/28.3-contract-design

# 原理版：20 行结构比较，纯标准库
GO111MODULE=off go run main.go
GO111MODULE=off go vet main.go

# 生产版：把 oasdiff 放到 PATH，然后编译门禁
cd production
GO111MODULE=off go build -o gate .
export PATH=/Users/shgopher/go/bin:$PATH

./gate -base ../fixtures/base.yaml -revision ../fixtures/optional.yaml    # rc=0 兼容
./gate -base ../fixtures/base.yaml -revision ../fixtures/semantic.yaml    # rc=0 语义盲区
./gate -base ../fixtures/base.yaml -revision ../fixtures/breaking.yaml    # rc=1 阻断
./gate -base ../fixtures/base.yaml -revision ../fixtures/bad.yaml         # rc=102 契约坏
./gate -base ../fixtures/base.yaml -revision ../fixtures/breaking.yaml -observe-only  # rc=0 只报告
```

`-observe-only` 是观察模式 / 回滚开关：发现破坏仍打印原因，但把退出码压回 0，用于灰度期的临时观察；正式门禁不要开。

## 夹具

- `fixtures/base.yaml`：已发布的 v1，响应含 `id`、`status`、`note` 与 `amount`（描述为元）。
- `fixtures/optional.yaml`：只加可选 `currency`，应放行。
- `fixtures/breaking.yaml`：新增必填查询参数 `channel`，并把 `status` 从 string 改成 integer，应阻断。
- `fixtures/semantic.yaml`：`amount` 类型仍是 integer，描述从元改成分；结构检查放行，用来演示语义盲区。
- `fixtures/bad.yaml`：故意写坏的 YAML，用来演示解析失败路径。

## 真实回显

- `raw/local-raw.txt`：本机六条路径的完整输出。
- `raw/remote-raw.txt`：远程 Ubuntu / Go 1.24.5 六条路径的完整输出。

两端逐块比对一致：兼容与语义变更 `gate exit=0`，破坏 `gate exit=1` 并列出两条 error，坏契约 `gate exit=102`，observe-only 下 `gate exit=1` 但进程退出码为 0。原理版两端输出逐字一致：

```text
amount   改类型      → 破坏
status   删除字段     → 破坏
note     新增字段     → 兼容
结论：存在破坏性变更 = true
注：单位/含义变化不改类型，结构比较查不出，需人工评审。
```

唯一会漂的是本机 oasdiff 的安装路径；输出内容由夹具和 `--fail-on ERR` 固定，不随时间变化。语义变更那条刻意保持 `exit=0`：这正是需要人工评审的理由，不是门禁失灵的 bug。
