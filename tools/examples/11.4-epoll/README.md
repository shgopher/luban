# 11.4-epoll：五种 IO 模型、就绪通知、LT 与 ET

[11.4 epoll 与 IO 多路复用](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.4-epoll与IO多路复用.md) 的配套证据。三份材料彼此独立，复制出去都能单独跑：

| 材料 | 回答什么 | 跑法 | 在哪端跑过 |
|---|---|---|---|
| `principle/main.go` | select/poll/epoll 的成本整数账 + ET 漏读账 | `cd principle && go run .` | 本机 go1.27.1 + 远程 go1.24.5，逐字一致 |
| `prod/epoll_echo.c` + `prod/client/` | 真 C epoll 服务器的正确 ET 骨架：小包/大包/50 并发 | `cd prod && gcc ... && sh run.sh 18084` | 远程 Ubuntu 24.04.1 + gcc 13.3.0 |
| `prod/et_once.c`、`prod/epperm.c` | ET 漏读挂死、普通文件 EPERM 两条失败路径 | 同 `run.sh` 一并跑 | 远程 Ubuntu 24.04.1 |

## 前置与版本

- Go：本机 go1.27.1（darwin/arm64），远程 go1.24.5（linux/amd64）；`principle/` 与 `prod/client/` 无第三方依赖，`go.mod` 只声明 `go 1.24`。
- C：epoll 是 Linux 系统调用，C 是其宿主语言，Go 不直接暴露 `epoll_ctl`/`EPOLLET`（Go 走 netpoller 封装），所以生产版用 C；gcc 13.3.0，编译参数 `-O2 -std=gnu11 -Wall`。
- 生产版只绑 `127.0.0.1`，端口默认 18084（echo）与 18085（et_once），跑前用 `ss -ltn` 确认空闲。
- 可退：脚本按自己启动的 PID `kill`，不碰任何既存进程；所有产物留在 `prod/` 与 `prod/raw/`，不做任何删除。

## 输出节选

原理版（三笔整数账 + ET 漏读账）：

```text
== 汇总：wait 阶段的总工作量（检查 + 解析，单位：次） ==
select/poll：2000 次/次 wait × 10000 = 20000000
epoll      ：20 次/次 wait × 10000 = 200000
差距       ：100 倍

== ET 的漏读账：一次事件只读 4096 B，对端发了 10000 B ==
读到 EAGAIN 需要 3 次 read（10000 = 4096 + 4096 + 1808）
ET 模式：只读 1 次就不读了，剩 5904 B；状态没变化，内核不再通知，连接挂死
```

生产版（远程真实回显，核心判定行）：

```text
== 路径1-3：正确 ET 骨架的 echo 服务器 ==
路径1 小包回声: 发=ping-11.4 收=ping-11.4 一致=true
路径2 大包回声: 发=10000 B 收=10000 B 完整=true
路径3 并发连接: 成功=50 失败=0（共 50 条，单个 epoll 实例）
== 路径4：ET 只 read 一次 → 大包挂死 ==
路径2 大包回声: 发=10000 B 收=4096 B 完整=false
== 路径5：普通文件加入 epoll → EPERM ==
epoll_ctl(ADD, 普通文件) rc=-1 errno=1(Operation not permitted)
== 可退 ==
echo PID=... 已停止 / et_once PID=... 已停止
```

## 浮动项与双端一致性

- 原理版：`principle/main.go` 不含任何环境相关数字，本机与远程输出逐字一致，sha1 `d6b07746b0b2f164dc440f3f4c5257bad46edd96`（见 `raw/principle-local.txt` 与 `raw/principle-remote.txt`）。
- 生产版：gcc/Go 版本号行与两个 PID 会浮动；去掉这两类浮动项后，核心判定行 sha1 `30adb472742065b4ae3689d2048cb542ea4776cb`（完整回显见 `raw/production.txt`）。
- 本机 macOS 没有 `<sys/epoll.h>`，生产版明确标为「未在 macOS 验证，缺 Linux 内核与 epoll 头文件」；不是「未跑」，而是在远程 Linux 真跑过。
