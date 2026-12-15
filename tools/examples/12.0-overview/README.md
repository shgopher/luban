# 12.0 集群资源调度概论 · 示例区

对应章节：[0-概论.md](../../../v2/L0-运行时底座/12-集群资源调度/0-概论.md)。

两个目录，各自独立可跑：

- `principle/`：原理版，纯 Go 标准库，把五个概念各写成一笔整数账。输入写死在常量里，不联网、不取系统时间、不用随机数。
- `prod/`：生产版，一个真实的 Go HTTP 调度服务，含配置基线闸门、资源向量过滤、主导份额、抢占与释放回退。

## 原理版

```sh
cd principle
go run .
```

真实输出（本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 逐字一致，sha1 同为 `b23b48b57365496730a12bd984688107c655fe46`；两端原文在 `raw-local.txt` / `raw-remote.txt`）：

```text
[1] 抽象：总量 100 核，空闲 30 核（30%），8 核任务放得下 0 台；整理后放得下 3 台
[2] 决策：12 个任务——单体 12 次决策；两层 15 次 offer（过期 3）；共享 16 次提交（冲突 4）
[3] 公平：按 CPU A=1 B=8（误判 A 更闲）；按主导份额 A=8 B=8（同等排队）
[4] 抢占：不抢占 high 0/2、low 8/8；配额内抢占 high 2/2、low 6/8，损失 384 拍
[5] 控制面：集中 1 点/宕机影响 12/12/冲突 0；非集中 12 点/影响 1/12/冲突 3；分片 3 点/影响 4/12/冲突 0
```

浮动说明：无。所有数字由源码常量算出，换架构、换 Go 版本都得到同一串输出。

## 生产版

```sh
cd prod
go build -o server .
sh run.sh bad   # 只跑三条坏配置失败路径，不监听端口
sh run.sh       # 起服务、跑六条路径、停进程
```

好配置全文（`config.good.env`，权限 0600）：

```text
BIND=127.0.0.1:18090
MODE=strict
NODES=a:4:8192,b:4:8192
```

真实输出（本机与远程逐字一致，sha1 同为 `c59041f9ef95a543437d943ae233032199f0e494`；`raw/local-*.txt` 与 `raw/remote-*.txt` 分别保存两端原文）：

```text
== 0 基线：好配置启动 ==
startup: listening 127.0.0.1:18090, mode=strict, nodes=2
== 1 放置：资源向量过滤（a、b 各 4 核 8192M）==
{"node":"a","preempted":"","task":"t1"}
{"allocs":1,"nodes":[{"node":"a","free":"1/4 cpu,7168/8192 mem"},{"node":"b","free":"4/4 cpu,8192/8192 mem"}]}
== 2 放不下：总量够、单机不够则 409 ==
{"error":"no-fit","task":"big"}
status=409
== 3 公平：主导份额把二维压成一维 ==
{"A_cpu":1,"A_dom":8,"A_mem":8,"B_cpu":8,"B_dom":8,"B_mem":1}
== 4 抢占：高优放不下时只杀低优 ==
{"allocs":2,"nodes":[{"node":"a","free":"1/4 cpu,7168/8192 mem"},{"node":"b","free":"0/4 cpu,7168/8192 mem"}]}
{"node":"a","preempted":"t1","task":"hi"}
== 5 回退：释放高优，资源归位 ==
{"released":"hi"}
{"allocs":1,"nodes":[{"node":"a","free":"4/4 cpu,8192/8192 mem"},{"node":"b","free":"0/4 cpu,7168/8192 mem"}]}
stopped
```

坏配置失败路径（两端逐字一致，sha1 同为 `188b0d91b6b31fd93d966182956dd617d05ae00e`）：

```text
== 失败路径：坏配置必须拒绝启动 ==
STARTUP ERROR: BASELINE FAIL: bind must be loopback (127.0.0.1), got 0.0.0.0:18090
wild exit=2
STARTUP ERROR: BASELINE FAIL: mode must be strict, got observe
observe exit=2
STARTUP ERROR: BASELINE FAIL: config mode must be 0600, got 0644
loose exit=2
```

浮动说明：JSON 字段顺序由 Go 的编码器按字母序稳定输出，不随运行变化；端口固定 18090，运行前请确认未被占用。服务只绑回环地址，只起停自己启动的进程，不删任何文件或目录。
