# s732：73.2 移动端架构的 fixture

对应节：[73.2 移动端架构：约束、三个决定与两层演示](../../../../v2/L4-组件与技术/73-前端与客户端架构/73.2-移动端架构.md)

这一目录有五组东西，全部在远程 Ubuntu 容器里真跑过一遍（2026-12-18）：原理版 outbox（Go）、生产版 outbox（Node 24 + SQLite 3.54.1，含 4 条失败路径与回退）、分层门禁（Kotlin fixture + grep）、网络串并行实验与首屏 JS 体积实验（Chromium 124）。

| 路径 | 是什么 | 支撑正文哪一段 |
|---|---|---|
| `principle/main.go` + `go.mod` | 原理版：只用 Go 标准库的 outbox（JSONL 落盘 + 假服务端去重），140 行 | 原理版 |
| `outbox/common.mjs` | 生产版共享：schema V1、幂等键 `eventId()`、166 B payload、WAL 配置 | 生产版 |
| `outbox/bench.mjs` | 实测 B：10 000 行写入、1000 个重复 key、全表扫、索引取 500、单条/每 50 条提交 | 生产版「可验」 |
| `outbox/reopen.mjs` | 新进程只读打开旧库，验证重启后数据还在、内存数组不在 | 生产版「可验」 |
| `outbox/e2e.mjs` | 失败路径 1：服务端 500 → 同 key 重试；确认包丢了重发回 duplicate | 失败路径一 |
| `outbox/crash.mjs` | 失败路径 2：事务提交前被 `kill -9`，未提交的 100 行不落盘 | 失败路径二 |
| `outbox/migrate.mjs` | 失败路径 3：旧 schema 缺列报错 → `ALTER TABLE` + `user_version` 升到 2 | 失败路径三 |
| `outbox/rollback.mjs` | 可退：`outbox.enabled=false` 退回直连（弱网下丢操作）、`min_supported` 回退放行 | 生产版「可退」 |
| `outbox/replay.mjs` | 重放取批：一条 SQL 取「每个聚合最早的 pending」50 条（8000 条 pending / 200 聚合，查询 0.48 ms） | 生产版「重放取批的那条 SQL」 |
| `layering/app/...` | 四层 fixture（Kotlin）：`presentation` / `domain` / `data` / `platform` 各一个文件 | 分层 |
| `layering/bad/domain/place_order.kt` | 反例：domain 直接 import `okhttp3.OkHttpClient` | 分层门禁 |
| `layering/gate.sh` | 门禁脚本：`grep` 扫 domain 目录的违规 import，命中退出码 1 | 分层 |
| `bench/gen-site.cjs` | 生成 4 个 JS 体积页（0 / 0.3 / 1 / 3 MB）与 4 个网络页（6/12 请求串行/并发） | 实测 A、实验 C |
| `bench/chrome-bench.cjs` | puppeteer 探针：`js` 模式量解析执行，`net` 模式量串并行 | 实测 A、实验 C |
| `raw/a-result.json` | 首屏 JS 体积实验（Chromium 124；中位数 + 最小值，附 loadavg） | 实测 A |
| `raw/c-result.json` | 网络串并行实验（Chromium 124；4G + CPU 4×，5 次中位数） | 网络是概率事件 |
| `raw/principle.txt` | 原理版在 `golang:1.27.1-bookworm`（go1.27.1）里的真实输出 | 原理版 |
| `raw/b-write.json` | 生产版基准（`node:24-bookworm-slim`，Node v24.24.0 / SQLite 3.54.1，5 轮中位数 + allRounds） | 生产版 |
| `raw/b-reopen.txt` | 重启后读回 `outbox.db` 的输出 | 生产版 |
| `raw/f-e2e.txt`、`f-crash.txt`、`f-migrate.txt`、`f-rollback.txt`、`f-replay.txt` | 四条失败路径 + 可退 + 重放取批的真实输出 | 生产版 |
| `raw/d-layering-gate.txt` | 分层门禁干净 / 反例两组输出 | 分层 |
| `raw/c-test.log`、`env.txt` | Chromium 网络实验的日志尾与环境 | 实验 C |

2026-11-21 在 macOS arm64 上跑的旧一轮原始输出（Node 26、Chrome 157、SQLite 写入 29.4 ms 那批数字）已移到 `.audit/73.2-s732-raw-macos-2026-11-21/`，正文不再引用。

## 跑法

原理版（Go 1.27.1 容器，只用标准库）：

```bash
cd tools/examples/73-frontend/s732/principle
docker run --rm -v "$PWD:/w" -w /w golang:1.27.1-bookworm go run .
```

分层门禁：

```bash
cd tools/examples/73-frontend/s732/layering
sh gate.sh app/src/main/kotlin/com/example/shop        # OK: domain clean (0 forbidden imports)，rc=0
sh gate.sh bad                                         # FAIL: domain 依赖了上层/框架，rc=1
```

生产版（Node 24 镜像，数据目录先建好）：

```bash
cd tools/examples/73-frontend/s732/outbox
mkdir -p /tmp/luban-732
docker run --rm -v "$PWD:/w" -v /tmp/luban-732:/tmp/luban-732 -w /w node:24-bookworm-slim sh -c '
  node bench.mjs /tmp/luban-732 &&
  node reopen.mjs /tmp/luban-732/outbox.db > /tmp/luban-732/b-reopen.txt &&
  node crash.mjs   /tmp/luban-732/outbox.db &&
  node migrate.mjs && node rollback.mjs && node e2e.mjs'
```

网络与 JS 实验（Chromium 124 镜像，先 `chmod -R a+rX` 并把输出目录 `chmod 777`，镜像里是以非 root 用户跑的）：

```bash
cd tools/examples/73-frontend/s732/bench
node gen-site.cjs ../site
docker run --rm -v "$PWD/../site:/site:ro" -v "$PWD/..:/work" -w /work/bench \
  -v /tmp/luban-732:/out -e NODE_PATH=/usr/src/app/node_modules \
  -e CHROME_PATH=/usr/bin/chromium-browser zenika/alpine-chrome:with-puppeteer \
  sh -c 'node chrome-bench.cjs net /site /out/c-result.json && node chrome-bench.cjs js /site /out/a-result.json'
```

## 浮动说明

- 主机是共享的 1 vCPU（AMD EPYC 7K62，容器里 1 core）：跑测试时 load average 在 5–17 之间波动，**绝对值偏大，只比同一轮里的相对倍率**（`b-write.json` 里保留了 5 轮的 `allRounds`，`a-result.json` 里保留了中位数与最小值，并记了开始/结束的 loadavg）。
- 网络实验与 JS 实验用 CDP 限速（4G：150 ms RTT / 1.6 Mbps）加 `Emulation.setCPUThrottlingRate`，CPU 降速只是代理，不等于真机。
- Chromium 网络实验证明不了「同域 6 连接上限」：`par12` 与 `par6` 几乎持平（0.96 倍），正文如实写「这组实验证明不了」。
- `outbox.db`（约 2.9 MB）不进仓库，跑完 `bench.mjs` 会在数据目录里重新生成。
- 手机闪存比服务器磁盘慢 3–10 倍是量级判断，没在真机验证；Android / iOS 的真机启动口径（`am start -W`、`os_signpost`）也没有跑，缺真机与两端构建链。