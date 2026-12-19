// 生成 73.2 的两组测速页面到目标目录（默认 /tmp/luban-732-site）：
//   js_0.html / js_0_3mb.html / js_1mb.html / js_3mb.html  —— 首屏 JS 体积 → 解析执行
//   c_serial6.html / c_par6.html / c_serial12.html / c_par12.html —— 6/12 个 120 ms 接口串行 vs 并发
const fs = require('node:fs');
const path = require('node:path');

const outDir = process.argv[2] || '/tmp/luban-732-site';
fs.mkdirSync(outDir, { recursive: true });

const page = (title, body) => `<!doctype html>
<meta charset="utf-8"><title>${title}</title>${body}
`;

// ---- 实验 A：首屏 JS 体积。每块约 152 字节：300 次整数运算 + 往 DOM 插 1 个节点
const sizes = [
  ['js_0.html', 0],
  ['js_0_3mb.html', 0.3],
  ['js_1mb.html', 1],
  ['js_3mb.html', 3],
];
for (const [htmlName, mb] of sizes) {
  const jsName = htmlName.replace('.html', '.js');
  const target = Math.round((mb * 1024 * 1024) / 152);
  if (mb === 0) {
    fs.writeFileSync(path.join(outDir, htmlName),
      page(htmlName, `<div id="root"></div>\n<script>performance.mark('content-ready');</script>`));
    continue;
  }
  const parts = ["performance.mark('js-start');\n"];
  for (let i = 0; i < target; i++) {
    parts.push(`(function(){var x=${1000 + i % 9000};for(var k=0;k<300;k++)x=(x*33+k)&0x7fffffff;var d=document.createElement('i');d.textContent=x;root.appendChild(d);})();\n`);
  }
  parts.push("performance.mark('content-ready');\n");
  const js = parts.join('');
  fs.writeFileSync(path.join(outDir, jsName), js);
  fs.writeFileSync(path.join(outDir, htmlName),
    page(htmlName, `<div id="root"></div>\n<script src="/${jsName}"></script>`));
  console.log(`${jsName}: ${Buffer.byteLength(js)} B, chunks=${target}`);
}

// ---- 实验 C：6 / 12 个请求，串行 await vs Promise.all
for (const n of [6, 12]) {
  for (const mode of ['serial', 'par']) {
    const name = `c_${mode}${n}.html`;
    const body = mode === 'serial'
      ? `const ids=[...Array(${n}).keys()];for(const i of ids){const d=await (await fetch('/api/slow?i='+i)).json();const li=document.createElement('li');li.textContent=d.i;root.appendChild(li);}`
      : `const ids=[...Array(${n}).keys()];const ds=await Promise.all(ids.map(i=>fetch('/api/slow?i='+i).then(r=>r.json())));for(const d of ds){const li=document.createElement('li');li.textContent=d.i;root.appendChild(li);}`;
    fs.writeFileSync(path.join(outDir, name),
      page(name, `<div id="root"></div>\n<script>(async()=>{const root=document.getElementById('root');${body}performance.mark('content-ready');})();</script>`));
  }
}
console.log('site generated at', outDir);