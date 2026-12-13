# 31.2-event-driven：事件驱动架构的两层演示

对应 [31.2 事件驱动架构](../../../v2/L2-架构风格/31-事件驱动/31.2-事件驱动架构.md)。两层用同一批 4 条事件（`e-1001`、`e-1002`、`e-1001` 重投、`e-1003` 毒事件）对账：有效 2、重投 1、死信 1。

## 原理版

```bash
cd principle
go run . carried   # 事件自带金额，零回查
go run . notify    # 只带 ID，按 order_id 回查
```

真实输出见 `raw/principle-carried-raw.txt` 与 `raw/principle-notify-raw.txt`。两版都得到副作用 2 次、死信 1 次、重投跳过 1 次；差别只在回查次数（0 vs 2）。逻辑固定，数字不漂。

## 回查基准

```bash
cd bench
go run .           # 内部跑 5 轮，取其中一轮贴正文
```

真实输出见 `raw/bench-raw.txt`。2 万次切片二分回查在 2.751–2.799 ms，直接读字段 0.012 ms；绝对毫秒随机器漂，能复现的是回查次数 20000 vs 0 与校验和相等。它只是进程内对照，不能替代 DB/HTTP 回查的生产估算。

## 生产版

```bash
# 远程 Linux（用户提供的 189.24.91.75，已配置公钥；只新建自己的容器与键，不删除任何既有对象）
docker run -d --name luban312-redis -p 56382:6379 redis:7.4.1-alpine redis-server --appendonly no
GOOS=linux GOARCH=amd64 go build -o /tmp/luban312-prod .
scp /tmp/luban312-prod root@189.24.91.75:/root/luban312-prod
```

一键复跑（换一个 `-prefix` 即可再跑一轮，不覆盖旧数据）：

```bash
ssh root@189.24.91.75 '
/root/luban312-prod -prefix luban312:v6 init
/root/luban312-prod -prefix luban312:v6 produce
/root/luban312-prod -prefix luban312:v6 -group coupon -consumer c-1 -crash-id e-1002 consume
/root/luban312-prod -prefix luban312:v6 -group coupon pending
/root/luban312-prod -prefix luban312:v6 -group coupon stats
/root/luban312-prod -prefix luban312:v6 fail-nogroup
/root/luban312-prod -addr 127.0.0.1:1 fail-nogroup
/root/luban312-prod -prefix luban312:v6 -group coupon -consumer c-1 -replay -dry consume
/root/luban312-prod -prefix luban312:v6 -group coupon -consumer c-1 -replay consume
/root/luban312-prod -prefix luban312:v6 -group audit addgroup
/root/luban312-prod -prefix luban312:v6 -group audit -consumer a-1 consume
/root/luban312-prod -prefix luban312:v6 -group coupon pending
/root/luban312-prod -prefix luban312:v6 stats
'
```

完整真实回显见 `raw/production-raw.txt`。`init` 与 `addgroup` 都会建组；重复建组会返回 `BUSYGROUP`，换前缀可重跑。失败路径四条：缺组 `NOGROUP`、Redis 不可达 `connection refused`、毒事件进 DLQ、ACK 前崩溃后从 PEL 重放。可退验证：`-dry` 不写状态、不 ACK；`-replay` 只读 PEL；`rewind` 把位点退回 `0` 后幂等集合不变。

版本：Redis 7.4.1-alpine、go-redis/v9 v9.7.0、本机 Go 1.27.1 交叉编译，远程 Linux 6.8（x86_64）。程序不执行 `DEL`/`FLUSHALL`；死信、去重与位点都留在远程自己的键前缀下，便于复查。
