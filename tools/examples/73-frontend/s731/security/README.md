# s731/security：前端安全基线的实测 fixture

[73.1 前端架构](../../../../../v2/L4-组件与技术/73-前端与客户端架构/73.1-前端架构.md) 增补节「前端安全基线（接 38.6）」的配套示例。

| 路径 | 是什么 | 支撑哪一节 |
|---|---|---|
| `site/page-unsafe.html` | 无 CSP 对照组：内联脚本直接执行 | 实测 1 |
| `site/page-csp-block.html` | CSP `script-src 'self'`：内联被拦、同源外链照跑 | 实测 2 |
| `site/page-csp-nonce.html` | CSP `script-src 'self' 'nonce-9f3a2c'`：带 nonce 跑、不带不跑 | 实测 3 |
| `site/page-sri.html`、`site/page-sri-good.html` | SRI：错哈希不执行、对哈希执行 | 实测 4 |
| `site/page-cookies.html` | `Set-Cookie`：`sid` 带 `HttpOnly; SameSite=Lax`，`theme` 不带 `HttpOnly` | 实测 5 |
| `site/page-postmessage.html`、`site/frame.html` | `postMessage` 只收 `e.origin === location.origin`；iframe 分别来自 `localhost` 与 `127.0.0.1` | 实测 6 |
| `server.js` | 站点服务器：按页发 CSP 头与 `Set-Cookie`，把 `PORT` 替换进跨源 iframe 地址 | 实测 1–6 |
| `tests/security-test.js` | CDP 驱动本机 Chrome 逐条测，`Page.addScriptToEvaluateOnNewDocument` 挂 `securitypolicyviolation` 收集器 | 实测 1–6 |
| `raw/00-env.txt`、`raw/01-security.txt` | 环境与真实回显 | 全文 |

## 跑法

```bash
cd tools/examples/73-frontend/s731/security
./run.sh
```

## 实测结论（2026-12-19，本机 macOS arm64 / Chrome 159.0.8154.59）

- 无 CSP：`inline ran = inline-ok | external = executed`
- CSP `script-src 'self'`：内联 `undefined`、外链 `executed`，违规 `script-src-elem blocked=inline`
- CSP nonce：带对 nonce 的内联跑（`inline-with-nonce-ok`）、没带的不跑，违规同上
- SRI：坏哈希 `undefined`、好哈希 `executed`
- Cookie：`document.cookie = theme=dark`；浏览器里 `sid(httpOnly=true,sameSite=Lax)` 与 `theme(httpOnly=false,sameSite=Lax)` 都在
- postMessage：只收下 `http://localhost:<port>` 同源 iframe 的那条，`http://127.0.0.1:<port>` 跨源 iframe 的没进 `accepted`
