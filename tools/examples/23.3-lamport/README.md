# 23.3 Lamport 逻辑时钟 · 示例区

对应正文：[23.3 Lamport 逻辑时钟](../../../v2/L1-分布式原理/23-时间、顺序与因果/23.3-Lamport逻辑时钟.md)

## 跑法

```bash
# 原理版：单个 Go 文件，不需要 go.mod
cd principle && go run main.go | tee raw.txt

# 生产版：两个独立进程，用 X-Lamport-Clock 请求头传时钟
cd .. && sh run.sh > production/raw-local.txt 2>&1
```

前置：Go 1.21+（本机实测 1.27.1，远程实测 1.24.5）、`curl`、本机 38081/38082 两个端口空闲。脚本只在本机临时目录写二进制、状态文件和日志，退出时结束自己启动的进程；不会删除仓库或远程机器上的任何已有内容。

`run.sh` 按固定顺序跑六组场景：正常透传、吞掉时钟头、`-enforce` 拒绝、并发同值、不带 `-state` 的重启、`-dryrun` 可退。

## 真实输出（本机 Go 1.27.1 / Darwin 24.6.0）

原理版 `go run main.go`：

```text
p1 a=1
p1 b=2
p2 c=3 (recv 2)
p2 d=4
p3 e1=1
p3 e2=2
p3 e3=3
b->c: C(b)=2 < C(c)=3 => true
a||e1: C(a)=1 == C(e1)=1 => true
a||e3: C(a)=1 < C(e3)=3, causality? no
d/e3: C(d)=4 > C(e3)=3, causality? no
p3 events: e1=1 e2=2 e3=3 (independent)
```

生产版关键四行（`production/raw-local.txt` 的 S1 / S2 / S3 / S4）：

```text
event=p1/b clock=2 send_header=2
peer_response status=200 body=ok id=p2 event=c clock=3
event=p1/b clock=2 send_header=<missing>
peer_response status=200 body=ok id=p2 event=c clock=1 violation=1
ok id=p1 send_clock=2 peer_status=400
event=p2/c header=missing status=400 rejected
id=p1 clock=1
id=p2 clock=1
```

完整六组回显见 [`production/raw-local.txt`](production/raw-local.txt)。同一脚本另在远程 Ubuntu 24.04.1 / Go 1.24.5 / Linux 6.8.0-48-generic 上跑过一轮，S1 正常路径的时钟值与本机一致；远程回显留在该机 `/tmp/luban233-remote-20261213-1939/production/raw-remote.txt`，未复制进仓库。

## 浮动说明

- 临时目录名由 `mktemp` 生成，回显里统一替换为 `<work>`，便于两端逐字比对。
- 端口固定为 38081 / 38082；被占用时脚本会在就绪检查处失败，换端口需同时改 `run.sh` 和正文命令。
- 事件名 `a`、`b`、`c` 只是打印标签，不参与时钟计算；计数只由 `Tick` / `Recv` 的规则决定。
- `-drop-header` 与 `-enforce` 是故障注入开关，不是生产默认配置：默认透传时钟头、默认不拒绝缺头请求，便于先观察再收紧。
- `-state` 是演示用的 JSON 文件；真实系统要把它落到持久存储并处理并发写，示例只展示「重启后计数不归零」这一个判定点。
