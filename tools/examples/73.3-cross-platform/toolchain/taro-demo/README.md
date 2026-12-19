# Taro 4.3.3 最小小程序（73.3 跨端方案·生产版）

对应章节：[73.3 跨端方案](../../../../v2/L4-组件与技术/73-前端与客户端架构/73.3-跨端方案.md)

## 钉死的版本

| 包 | 版本 | 说明 |
|---|---|---|
| `@tarojs/cli`、`@tarojs/webpack5-runner`、`@tarojs/taro` 等 | 4.3.3 | 2026-11-13 发布，见 `package.json` |
| `webpack` | 5.91.0 | 必须精确匹配 `@tarojs/webpack5-runner@4.3.3` 的 peer 依赖；写 5.97.1 会 `ERESOLVE` |
| `react` / `react-dom` | 18.3.1 | Taro React 运行时 |
| `@babel/core` / `@babel/preset-react` | 7.26.0 / 7.26.3 | `babel-preset-taro` 把 preset-react 列为可选 peer，不装会在构建期失败 |

项目结构：`config/index.js`（Taro 配置，weapp + h5）、`src/app.config.js`、`src/app.js`、`src/pages/index/index.jsx`（页面）、`src/shared/domain-logic.js`（与 `reuse/domain-logic.js` 同一份共享业务逻辑）、`scripts/check-package-size.mjs`（主包 2 MiB 守门）。

## 跑法（远程 Ubuntu 24.04.1 / Docker 29.10.2 实跑）

```bash
cd toolchain/taro-demo
docker run --rm --name luban733-taro -v "$PWD":/w -v luban733-npm:/root/.npm -w /w \
  node:26.10.0-bookworm \
  sh -c 'npm install --no-audit --no-fund && npx taro --version && npx taro build --type weapp && node scripts/check-package-size.mjs dist'
```

环境：Node v26.10.0、npm 11.19.1；首次 `npm install` 需下载约 600 MB 依赖与缓存，远程 1 vCPU 约 5 分钟，构建本身约 1 分 40 秒。

## 真实输出（摘录，完整见 `raw/e-taro-build.txt`）

```text
👽 Taro v4.3.3
4.3.3
...
✔ Webpack
  Compiled successfully in 1.40m
主包文件 17 个，合计 328721 字节（321.0 KiB），上限 2 MiB = 2097152 字节
  taro.js                                  135976 B
  app.js                                    96276 B
  base.wxml                                 55766 B
  pages/index/index.js                      19942 B
  vendors.js                                15656 B
  runtime.js                                 2187 B
✓ 主包在预算内，剩余 1727.0 KiB
```

产物在 `dist/`：`app.js`、`app.json`、`app.wxss`、`base.wxml`、`comp.js/json/wxml`、`pages/index/index.js/json/wxml`、`runtime.js`、`taro.js`、`vendors.js`、`utils.wxs` 等 17 个主包文件。

## 三条真实失败路径

1. **依赖版本错配**：`webpack` 写成 5.97.1 时 `npm install` 退出码 1，报 `ERESOLVE`（`Found: webpack@5.97.1`，`peer webpack@"5.91.0" from @tarojs/webpack5-runner@4.3.3`）；钉回 5.91.0 后通过。原文见 `raw/e-taro-webpack-conflict.txt`。
2. **构建期缺 Babel 预设**：`npm install` 成功后构建到 92% 被 `babel-loader` 拦下：`Cannot find module '@babel/preset-react'`，退出码 1；补 `@babel/preset-react@7.26.3` 后成功。原文见 `raw/e-taro-missing-preset.txt`。
3. **不在项目根目录跑命令**：在只有 `package.json` 的空目录里跑 `taro info`，报 `找不到项目配置文件config/index，请确定当前目录是 Taro 项目根目录!`，退出码 1。

## 可退与守门

- **主包预算守门**：`node scripts/check-package-size.mjs dist` 通过时退出码 0；把预算临时压到 `--limit-mb 0.3` 会输出 `✗ 主包超限：328721 > 314572.8` 并以退出码 1 结束，可在 CI 里当 dry-run。
- **主包超限的业务退路**：把重页面挪进分包、大库改按需加载，再跑构建与守门。
- **线上回退**：小程序在微信公众平台后台「版本管理 → 线上版本 → 版本回退」切回上一版（需要管理员账号，本次未做自动化验证，缺小程序 AppID 与管理员权限）；H5 侧切回旧路由或原生页面承载。

## 清理

```bash
rm -rf dist node_modules package-lock.json
docker rm -f luban733-taro 2>/dev/null || true
```