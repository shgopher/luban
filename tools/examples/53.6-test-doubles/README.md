# 53.6 测试替身 · 示例区

对应章节：[53.6 测试替身：用 fake 测行为，别用 mock 绑实现](../../../v2/L5-工程效能/53-测试与质量保障/53.6-测试替身.md)。

两层演示：原理版用一段支付逻辑 + dummy/stub/spy/fake 四种实现，纯标准库，`go run` 直接看四档替身各断言什么；生产版是一个真 Go 模块，用 `go.uber.org/mock`（gomock）生成 mock，跑「默认全绿」与「重构调用形状后 mock 红、fake 仍绿」两条对照路径，把「mock 绑实现、fake 绑行为」变成可复跑的证据。

## 跑法

```bash
# 原理版：纯标准库，无依赖
cd tools/examples/53.6-test-doubles/principle && go run main.go

# 生产版：默认全绿 + 覆盖率
cd tools/examples/53.6-test-doubles/production
go mod tidy
go test -v ./...
go test -cover ./...

# 对照：把实现换成「行为不变、调用形状变了」的重构版
go test -tags refactor -v ./...                       # mock 测试变红，fake 测试仍绿
go test -tags refactor -v -run 'TestPay_WithFake|TestPay_StoreDown' ./...  # 只跑 fake：绿
go test -tags refactor -v -run 'TestPay_WithMock' ./...                   # 只跑 mock：红

# 重新生成 mock（需要 mockgen）
go install go.uber.org/mock/mockgen@v0.5.0
mockgen -source=types.go -destination=mock_store_test.go -package=doubles

# 远程一键编排（需在远程服务器上，代码放 /root/luban536-20261216/）
sh run-remote.sh
```

前置：Go 1.24+（远程原生 go1.24.5、本地 go1.27.1、Docker `golang:1.24.5-alpine` 均验证过）。生产版需要联网拉 `go.uber.org/mock v0.5.0` 一次，之后走模块缓存。

## 真实输出与验证环境

- `raw/remote-native.txt`：远程 Ubuntu 24.04.1 / 原生 go1.24.5，六条路径逐条真实回显：原理版三行输出、默认三测试 PASS、覆盖率 80.0%、refactor 全量 1 红 2 绿（mock 报 `Unexpected call to Get` + `missing call(s) to Save/Notify`）、只跑 fake 绿、只跑 mock 红（退出码 1）。
- `raw/remote-docker.txt`：远程 Docker 29.10.2 尝试记录——当时宿主 load 19、可用内存 776MB，容器内 go 编译被 OOM（exit 137），未取得回显，如实记录后退本地 Docker。
- `raw/local-docker.txt`：本地 Docker 29.9.2 / `golang:1.24.5-alpine`，同样六条路径全部跑通，结论与远程原生一致（除绝对路径前缀与耗时外逐字相同）。
- `raw/local-docker-mockgen.txt`：同一镜像内 `go install go.uber.org/mock/mockgen@v0.5.0` 后真实生成 mock，8 个方法签名与随书 `mock_store_test.go` 规范化逐字一致，生成临时文件已删除。

验证优先级：先远程原生（全通过）→ 再远程 Docker（OOM，如实记录）→ 退本地 Docker（全通过）。远程只写入 `/root/luban536-20261216/`，容器全部 `--rm`，未删除远程任何既有内容；用户口令未落盘，SSH 用密码参数一次性连接。

## 浮动说明

- `go test` 末尾耗时（`0.018s` / `0.301s` 等）随机器而变，判定只看 PASS/FAIL、断言信息与退出码。
- 覆盖率 `80.0%` 随被测文件变动；示例固定，三端一致。
- mock 失败信息里的绝对路径（`/root/...` 或 `/Users/...`）只是编译位置，不影响断言内容；可复跑的稳定事实是：重构版多调了一次 `Get`，mock 立刻报 `Unexpected call` 和 `missing call(s)`，而 fake 测试不关心调用次数，照旧全绿。
