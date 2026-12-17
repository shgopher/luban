# 53.2 单元测试 · 示例区

对应章节：[53.2 单元测试：测行为、隔离依赖、可重复](../../../v2/L5-工程效能/53-测试与质量保障/53.2-单元测试.md)。

两层演示：原理版是一个 60 行以内的表驱动小运行器，手写用例、逐条比对，看清「表驱动 = 数据 + 循环 + 断言」；生产版是一个真 Go 模块，跑通 `go test` 的绿灯、单条失败、覆盖率、fuzz 抓崩溃、修复后复跑五条路径。

## 跑法

```bash
# 原理版：纯标准库
cd tools/examples/53.2-unit-test && go run principle/main.go

# 生产版：绿灯 + 覆盖率
cd tools/examples/53.2-unit-test/production
go test ./...
go test -cover ./...

# 失败路径 1：用 broken 标签换掉被测函数，让「负数」用例失败
go test -tags broken -v -run 'TestParseAmount/负数' ./...

# 失败路径 2：fuzz 抓 FirstByte("") 的越界 panic
go test -tags fuzzbug -run='^$' -fuzz=FuzzFirstByte -fuzztime=5s ./...
# 修复后再 fuzz：绿灯
go test -tags fuzzfixed -run='^$' -fuzz=FuzzFirstByteFixed -fuzztime=5s ./...

# 一条命令全流程
cd tools/examples/53.2-unit-test && sh run-remote.sh
```

前置：Go 1.24+（远程原生 go1.24.5，本地 go1.27.1，Docker `golang:1.24-alpine` 均为 go1.24.x）。

## 真实输出与验证环境

- `raw/remote-native.txt`：远程 Ubuntu 24.04.1 / 原生 go1.24.5，路径 1–6（原理版、绿灯、verbose、覆盖率、单条失败、全量失败）逐条真实回显。fuzz 两步因宿主 load 30+、可用内存 < 330MB 被 OOM（exit 137），改本地 Docker。
- `raw/remote-docker.txt`：远程 Docker 29.10.2 / `golang:1.24-alpine` 同样因宿主负载与内存不足被 OOM（exit 137），只取到原理版开头，已如实记录。
- `raw/local-docker.txt`：本地 Docker 29.9.2 / `golang:1.24-alpine`，8 条路径全部真实回显：绿灯 RC=0、覆盖率 75.0%、单条失败 RC=1、全量失败 RC=1、fuzz 抓崩溃 RC=1（崩溃输入 `5838cdfae7b16cde`，空串越界）、修复后 fuzz 5 秒 45 万次执行 0 崩溃 RC=0。
- `raw/local-fuzz.txt`、`raw/local-fuzz-rerun.txt`、`raw/local-fuzz-fixed.txt`：本机 go1.27.1 单独复跑 fuzz 崩溃、重放与修复后复跑。

远程验证只建过 `/root/luban532-20261216/`，SSH 全程 BatchMode 公钥、用户口令未使用也未落盘；fuzz 生成的 `testdata/fuzz/` 已清理，远程与本地均无残留语料。未删除远程任何既有内容。

## 浮动说明

- `go test` 末尾耗时（`0.002s` / `0.509s` 等）随机器而变，判定只看 PASS/FAIL 与退出码。
- fuzz 每次找到的首个输入哈希、execs 与 execs/sec 会变；可复跑的稳定事实是：有 bug 的版本必在几秒内抓到「长度 0 的字符串」并越界，修复版 5 秒内 `new interesting: 0`。
- `coverage: 75.0%` 随被测文件变动；示例固定，三端一致。
