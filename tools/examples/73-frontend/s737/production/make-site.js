// 生成生产版静态站点：固定算法，反复跑字节数不变。
// 用法：node make-site.js   → 写出 site/index.html 与 site/static/app.<hash>.js / .css
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');

const out = path.join(__dirname, 'site');
fs.mkdirSync(path.join(out, 'static'), { recursive: true });

// 约 180 KB 的业务 JS：每行一个渲染函数，内容稳定、可压缩
const jsLines = [];
for (let i = 0; i < 2400; i++) {
  jsLines.push(`export function renderRow${i}(item) { return '<li data-id="' + item.id + '" class="row-${i % 16}">' + item.title + '</li>'; }`);
}
const js = jsLines.join('\n') + '\n';
const jsName = `app.${crypto.createHash('sha256').update(js).digest('hex').slice(0, 8)}.js`;

// 约 12 KB 的样式
const cssLines = [];
for (let i = 0; i < 400; i++) cssLines.push(`.row-${i % 16} .cell-${i} { padding: ${i % 8}px ${i % 12}px; color: #${((i * 2654435761) >>> 8 & 0xffffff).toString(16).padStart(6, '0')}; }`);
const css = cssLines.join('\n') + '\n';
const cssName = `app.${crypto.createHash('sha256').update(css).digest('hex').slice(0, 8)}.css`;

// index.html 略大于 1 KB：这样「默认只压 HTML」的对照才看得到压缩头
const filler = Array.from({ length: 12 }, (_, i) => `<p>第 ${i + 1} 段占位文案：用于让入口 HTML 超过 1 KB 的压缩门槛。</p>`).join('\n');
const html = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>商品列表 · 性能预算示例</title>
<link rel="stylesheet" href="/static/${cssName}">
</head>
<body>
<h1>商品列表</h1>
${filler}
<script type="module" src="/static/${jsName}"></script>
</body>
</html>
`;

fs.writeFileSync(path.join(out, 'static', jsName), js);
fs.writeFileSync(path.join(out, 'static', cssName), css);
fs.writeFileSync(path.join(out, 'index.html'), html);
console.log(`index.html ${Buffer.byteLength(html)} B`);
console.log(`static/${jsName} ${Buffer.byteLength(js)} B`);
console.log(`static/${cssName} ${Buffer.byteLength(css)} B`);