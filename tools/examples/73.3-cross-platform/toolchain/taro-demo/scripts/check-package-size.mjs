// 主包体积守门：按微信官方「单个分包/主包不能超过 2M」检查 dist 里的主包字节数。
// 用法：node scripts/check-package-size.mjs dist [--limit-mb 2]
import fs from 'node:fs';
import path from 'node:path';

const dir = process.argv[2] || 'dist';
const limitMbIdx = process.argv.indexOf('--limit-mb');
const limitMb = limitMbIdx > -1 ? Number(process.argv[limitMbIdx + 1]) : 2;
const limit = limitMb * 1024 * 1024;

if (!fs.existsSync(dir)) {
  console.error(`✗ 找不到构建目录 ${dir}，先跑 npm run build:weapp`);
  process.exit(2);
}

const appJson = JSON.parse(fs.readFileSync(path.join(dir, 'app.json'), 'utf8'));
const subRoots = (appJson.subPackages || appJson.subpackages || []).map((s) => s.root.replace(/\/$/, '') + '/');

let total = 0;
const files = [];
function walk(d) {
  for (const name of fs.readdirSync(d)) {
    const p = path.join(d, name);
    const st = fs.statSync(p);
    if (st.isDirectory()) walk(p);
    else {
      const rel = path.relative(dir, p).split(path.sep).join('/');
      if (subRoots.some((r) => rel.startsWith(r))) continue; // 分包不算主包
      files.push({ rel, bytes: st.size });
      total += st.size;
    }
  }
}
walk(dir);
files.sort((a, b) => b.bytes - a.bytes);
console.log(`主包文件 ${files.length} 个，合计 ${total} 字节（${(total / 1024).toFixed(1)} KiB），上限 ${limitMb} MiB = ${limit} 字节`);
for (const f of files.slice(0, 6)) console.log(`  ${f.rel.padEnd(38)} ${String(f.bytes).padStart(8)} B`);
if (total > limit) {
  console.error(`✗ 主包超限：${total} > ${limit}（超出 ${(total - limit)} 字节）`);
  process.exit(1);
}
console.log(`✓ 主包在预算内，剩余 ${((limit - total) / 1024).toFixed(1)} KiB`);