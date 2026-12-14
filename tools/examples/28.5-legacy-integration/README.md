# 28.5 遗留系统集成：可复跑示例

对应正文：[28.5 遗留系统集成：防腐层、绞杀者](../../../v2/L2-架构风格/28-面向服务与集成/28.5-遗留系统集成.md)。

一个独立 Go module，不依赖 Redis / MySQL / 外部服务。验证环境：

- 本机：Go 1.27.1 darwin/arm64。
- 远程：`root@189.24.91.75`，Ubuntu 24.04 / Linux 6.8 / Go 1.24.5 linux/amd64，公钥登录。远程只在 `/tmp/luban285-1797146442/` 新建目录并写入，未删除、未覆盖任何已有对象。
- 两端 `go vet ./...` 均为 0；原理版输出两端逐字一致（`raw/principle-local.txt` 与 `raw/principle-remote.txt` diff 为空）；生产版关键回显两端逐字一致（`raw/local-raw.txt` 与 `raw/remote-raw.txt`）。

## 跑法

```bash
cd tools/examples/28.5-legacy-integration
go vet ./...
go run ./principle          # 原理版：ACL 翻译 + 双跑对账 + 路由切换
bash run.sh                 # 生产版：三服务 + 对账 + 失败路径 + lint，退出自动关掉本脚本起的进程
```

`run.sh` 的端口可用环境变量覆盖：`LEGACY_ADDR`（默认 127.0.0.1:38085）、`NEW_ADDR`（38086）、`GATEWAY_ADDR`（38087）。生产版服务只监听回环地址；旧 / 新 / 网关是三个真实 HTTP 进程，路由配置每次请求重新读取，因此改配置即可切流与回切，不需要重启。

## 真实回显（关键几行）

原理版：

```text
ACL c-1001 -> {ID:c-1001 Frozen:false AmountCents:80000} | 直读旧表 -> {ID:c-1001 Frozen:false AmountCents:80000} | 一致
ACL c-1002 -> {ID:c-1002 Frozen:true AmountCents:12345} | 直读旧表 -> {ID:c-1002 Frozen:true AmountCents:1234500} | 不一致
ACL c-1003 拒绝: ERR_LEGACY_9: 已注销 | 直读旧表却返回 {ID:c-1003 Frozen:false AmountCents:5000}
手算对账: 比较 3 条, 不一致 2 条
路由第 1 次: route=old 实际服务=old
路由第 2 次: route=new 实际服务=new
路由第 3 次: route=old 实际服务=old
```

生产版（完整见 `raw/local-raw.txt` / `raw/remote-raw.txt`）：

```text
=== 旧系统原始回显 ===
{"CUST_NO":"c-1002","STAT":1,"AMT_UNIT":2,"AMT":12345}
=== 新系统领域回显 ===
{"id":"c-1002","frozen":true,"amount_cents":12345}
=== 网关 dry-run ===
{"id":"c-1002","frozen":true,"amount_yuan":12345,"served_by":"old","drift":true}
=== 切到新实现 ===
{"id":"c-1002","frozen":true,"amount_cents":12345,"served_by":"new","drift":true}
=== 一键回切 ===
{"id":"c-1002","frozen":true,"amount_yuan":12345,"served_by":"old","drift":true}
[DUAL] id=c-1002 old={ID:c-1002 Frozen:true AmountCents:1234500} acl={ID:c-1002 Frozen:true AmountCents:12345} new={ID:c-1002 Frozen:true AmountCents:12345} drift=true route=old served=old dry_run=true
http_code=502
{"error":"upstream legacy: Get \"http://127.0.0.1:38085/legacy/customer?id=c-1002\": dial tcp 127.0.0.1:38085: connect: connection refused"}
配置检查失败: 配置 production/route-bad.json 的 route="banana" 非法，只接受 old/new
check exit=2
fixtures/domain-before/order.go:5: 命中旧字段 STAT
fixtures/domain-before/order.go:6: 命中旧字段 AMT_UNIT
findings=2 verdict=FAIL
lint-before exit=1
findings=0 verdict=PASS
lint-after exit=0
```

## 数字怎么来的

- `AMT_UNIT=2` 表示 `AMT` 已是「分」，`12345` 分 = 123.45 元。ACL 归一到 `AmountCents=12345`；直读旧表的写法把它当元再乘 100，得到 `1234500` 分 = 12345 元，正好放大 100 倍（`1234500 ÷ 12345 = 100`）。
- `STAT=9` 在旧系统里是「注销」但没文档；ACL 返回 `ERR_LEGACY_9`，直读旧表则把它当成普通用户（`Frozen:false`）。
- 双跑日志里的 `drift=true` 是「旧网关视图与新服务视图不一致」，由程序逐条比较得出；三条路由日志的 `drift` 都为 true，因为比较的是两套实现的输出差异，与当次由谁服务无关。
- lint 的 2 / 0 来自两个 fixture 文件：`domain-before` 里领域结构体直接用了 `STAT` 与 `AMT_UNIT`，`domain-after` 里换成 `Frozen` 与 `AmountCents`。扫的是真实 `.go` 文件，退出码 1 / 0 由二进制直接返回（`go run` 会把非零码转成 `exit status N`，要判退出码请先 `go build`）。

## 浮动说明与边界

- 端口被占用时按上面的环境变量换端口；回显里的地址随之变化，其余字段不变。
- `connection refused` 的具体系统文案在 macOS / Linux 上略有差异，两端本次输出已逐字一致；换机器只认 `http_code=502` 与 `upstream legacy` 前缀。
- 旧 / 新服务是内存里的三行样例数据，不是生产数据库；本节演示的是边界与切流机制，真实项目要接旧库的只读连接与真实契约，未验证部分（具体数据库驱动、权限、停机窗口）在正文里标了「未验证 + 缺什么条件」。
