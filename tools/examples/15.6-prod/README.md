# 15.6-prod：能取消、能背压、能优雅退出的 HTTP 服务

[15.6 并发原语：channel、context、sync](../../../v2/L0-运行时底座/15-语言运行时/15.6-并发原语.md) 的生产层配套代码：把请求 `context`、有界 channel、`Mutex`、`WaitGroup` 接进一个真实 HTTP 服务。

```bash
cd tools/examples/15.6-prod
go build -o /tmp/luban-156-prod .
/tmp/luban-156-prod                                  # 监听 127.0.0.1:18080
curl --noproxy '*' 'http://127.0.0.1:18080/export?ms=40'
curl --noproxy '*' --max-time 0.08 'http://127.0.0.1:18080/export?ms=500'
kill -TERM <pid>                                     # 优雅退出，不删任何文件
```

## 本机真实回显（Go 1.27.1 / darwin arm64 / M1）

```text
$ curl --noproxy '*' 'http://127.0.0.1:18080/export?ms=40'
ok ms=40

$ curl --noproxy '*' -sS --max-time 0.08 'http://127.0.0.1:18080/export?ms=500'
curl: (28) Operation timed out after 85 milliseconds with 0 bytes received

$ for i in 1 2 3 4 5; do curl -s -o /dev/null -w '%{http_code} ' "...?ms=400" & done
200 200 200 200 429

$ kill -TERM <pid>
$ cat 服务日志
listening on 127.0.0.1:18080
worker 0 done: 40ms
worker 1 canceled: context canceled
worker 1 done: 400ms
worker 0 done: 400ms
worker 0 done: 400ms
worker 1 done: 400ms
shutdown ok done=5
```

`worker 1 canceled: context canceled` 对应被客户端超时打断的请求：请求 ctx 一取消，worker 立刻放下活；那条 500ms 的工作没有继续占用槽位。`429` 对应队列（cap=2）+ 2 个 worker 全满时的降级路径——背压发生在接请求的地方，不是把请求堆进内存。

## 远程复核（Go 1.24.5 / linux amd64 / 1 vCPU）

同一份代码在远程 1 vCPU 机器上编译运行，两条主路径输出一致：

```text
$ go run ../15.6-principle    # 逐字同本机
channel: count=3 sum=6
mutex: n=2000
atomic: n=2000
context: context deadline exceeded

$ curl --noproxy '*' 'http://127.0.0.1:18080/export?ms=40'
ok ms=40
$ curl --noproxy '*' -sS --max-time 0.08 'http://127.0.0.1:18080/export?ms=500'
curl: (28) Operation timed out after 80 milliseconds with 0 bytes received
$ kill -TERM <pid>; cat 日志
listening on 127.0.0.1:18080
worker 0 done: 40ms
worker 1 canceled: context canceled
shutdown ok done=1
```

## 可退

- 停服务用 `kill -TERM <pid>`：走完整条关闭链（停止接收 → `Shutdown` → `close(jobs)` → `wg.Wait()` → 关计数），进程正常退出。
- 改坏了直接 `git checkout -- tools/examples/15.6-prod/main.go`；服务不写磁盘、不改系统配置，重启即回到初始状态。
- 端口 18080 被占用时改 `Addr` 一行；不要用 `kill -9` 测优雅退出。

## 浮动说明

- `curl` 超时报的毫秒数（本机 85ms、远程 80ms）随 `--max-time` 的向上取整与调度漂移，属于预期浮动；`status=000` 与 `context canceled` 是稳定部分。
- 5 并发里哪一个拿到 429 取决于调度，稳定的是「总共 4 个 200 + 1 个 429」。
- 日志里 `worker 0/1` 与 400ms 工作的对应关系会变；`shutdown ok done=N` 的 N 等于实际完成的工作数。
