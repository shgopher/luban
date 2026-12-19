# 73.3 跨端方案：示例区

对应章节：[73.3 跨端方案](../../../v2/L4-组件与技术/73-前端与客户端架构/73.3-跨端方案.md)

本目录是文章里全部数字与命令的可复跑版本，分四块：`bridge/`（序列化与通道微基准）、`reuse/`（复用率字节账）、`toolchain/taro-demo/`（真实 Taro 4.3.3 小程序构建）、`raw/`（原始输出摘录）。

## 环境与口径

- 性能数字（文章原理版）：**本地 Docker 29.9.2，macOS arm64，8 vCPU**。序列化用 `node:26.10.0-bookworm`（Node v26.10.0）；浏览器通道用 `zenika/alpine-chrome:with-puppeteer`（无头 Chromium 124.0.0.0）。
- 为什么性能不用远程：远程 Ubuntu 24.04.1 / Docker 29.10.2 只有 1 vCPU，实验时 `load average` 14–19，功能脚本能跑通但时延被放大到失真，因此按「远程优先、不行回退本地 Docker」改用本地 Docker 取性能数字。
- Taro 构建（文章生产版）：**远程 Ubuntu 24.04.1 / Docker 29.10.2**，镜像 `node:26.10.0-bookworm`，真编出 `dist/` 并跑通体积守门。
- 绝对值会漂：换机器、换 CPU 会带来 10%–30% 抖动，文章里更信「斜率」与「量级」。

## 1. 序列化微基准 `bridge/json-bench.mjs`

```bash
docker run --rm -v "$PWD/bridge":/w -w /w node:26.10.0-bookworm node json-bench.mjs
```

做法：造一份 1.10 MiB（1,158,207 字节、3,629 条记录）的对象，热身 3 次，5 轮 × 每轮 20 次取中位。真实输出见 [raw/a-json-node26-docker.txt](raw/a-json-node26-docker.txt)：

```text
stringify 5.31 ms | parse 3.93 ms | roundtrip 10.52 ms | structuredClone 8.76 ms
吞吐 105 MiB/s；斜率 0.0093 ms/KiB
```

## 2. 浏览器通道微基准 `bridge/channel*`

`channel.html` 是父页面，`child.html` 是被嵌入的同源 iframe；`channel-run.mjs` 与 `channel-puppeteer.cjs` 通过 puppeteer 驱动无头 Chromium。一轮 1,000 次严格串行 ping-pong（父发带 `seq` 的小对象，收到同序号回执再发下一次），三轮取中位。

```bash
docker run --rm -v "$PWD/bridge":/w -w /w zenika/alpine-chrome:with-puppeteer \
  node channel-run.mjs
```

真实输出见 [raw/a-channel-docker.txt](raw/a-channel-docker.txt)：

- iframe `postMessage` 1000 次均值 **85.1 µs/次**；`MessageChannel` **50.8 µs/次**。
- 两边 p90 均 0.1 ms、p99 均 0.5 ms；差值恰好为 0 的样本 410/1000 与 642/1000（`performance.now()` 被降精度，单次样本不可信，只看总时长 ÷ 次数）。
- payload 扫描（iframe，200 往返 × 3 轮）：0 B 21.1 ms；4 KiB 28.3 ms；64 KiB 48.7 ms；256 KiB 160.9 ms；1 MiB 579.7 ms（单次 2.90 ms，相对空载荷 27.5×）。

## 3. 复用率字节账 `reuse/`

`gen-logic.mjs` 生成 `domain-logic.js`（86 个字段校验器 + 12 个格式化函数 + 15 条状态流转）；`shells/ios-shell.js`、`shells/android-shell.js` 是两个平台薄壳；`test-logic.mjs` 跑逻辑自测；`build-account.mjs` 量两种组织的源码、gzip、产物字节与改动落点。

```bash
docker run --rm -v "$PWD/reuse":/w -w /w node:26.10.0-bookworm \
  sh -c 'node test-logic.mjs && node build-account.mjs'
```

真实输出见 [raw/c-logic-runs.txt](raw/c-logic-runs.txt) 与 [raw/c-reuse-account.txt](raw/c-reuse-account.txt)：逻辑 15,468 B；两壳 1,062 B / 1,076 B；组织① 源码 17,606 B、组织② 33,074 B（差 15,468 B）；每文件 gzip 5,589 vs 9,884；两个 App 产物 gzip 合计均 9,531 B（差 0）；改一处落点 1 vs 2；按代码字节复用率 87.9% 对 0%；同名函数 100% 对 100%。

## 4. Taro 4.3.3 最小小程序 `toolchain/taro-demo/`

见 [toolchain/taro-demo/README.md](toolchain/taro-demo/README.md)。三步：安装、构建、主包预算守门。

```bash
docker run --rm --name luban733-taro \
  -v "$PWD/toolchain/taro-demo":/w -w /w node:26.10.0-bookworm \
  sh -c 'npm install --no-audit --no-fund && npx taro --version && npx taro build --type weapp && node scripts/check-package-size.mjs dist'
```

真实结果（远程 Docker，[raw/e-taro-build.txt](raw/e-taro-build.txt)）：

```text
👽 Taro v4.3.3 / 4.3.3
✔ Webpack  Compiled successfully in 1.40m
主包文件 17 个，合计 328721 字节（321.0 KiB），上限 2 MiB = 2097152 字节
  taro.js 135976 B / app.js 96276 B / base.wxml 55766 B / pages/index/index.js 19942 B
  vendors.js 15656 B / runtime.js 2187 B
✓ 主包在预算内，剩余 1727.0 KiB
```

四条真实失败路径：

| 失败路径 | 现象 | 原始输出 |
|---|---|---|
| `webpack` 误设 5.97.1 | `npm install` 报 `ERESOLVE`，退出码 1；`@tarojs/webpack5-runner@4.3.3` 要求 `webpack@5.91.0` | [raw/e-taro-webpack-conflict.txt](raw/e-taro-webpack-conflict.txt) |
| 缺 `@babel/preset-react` | 构建 92% 时 `babel-loader` 报 `Cannot find module '@babel/preset-react'`，退出码 1；它是可选 peer 依赖 | [raw/e-taro-missing-preset.txt](raw/e-taro-missing-preset.txt) |
| 不在项目根目录跑 `taro info` | 报 `找不到项目配置文件config/index`，退出码 1 | [raw/e-taro-build.txt](raw/e-taro-build.txt) |
| 主包超限（`--limit-mb 0.3`） | 输出 `✗ 主包超限：328721 > 314572.8`，退出码 1 | [raw/e-taro-build.txt](raw/e-taro-build.txt) |

## 5. 清理

所有容器都带 `--rm`（或验证后 `docker rm -f`），宿主机不需要保留 `node_modules` 与 `dist`；远程临时目录 `/root/luban733` 在验证后整目录删除。

```bash
docker rm -f luban733-taro-local 2>/dev/null || true
docker images | grep -E 'node:26.10.0-bookworm|zenika/alpine-chrome'  # 如不再用可 docker rmi
```