// 73.6 原理版：只用 Node 内置模块的「AI 味 + 上线卫生」正则检查器。
// 跑法：node slop-lint.mjs ../site/slop.html ../site/fixed.html
// 它只按文本模式找「有没有」，不计算浏览器里的真实样式与焦点顺序。
import { readFileSync } from 'node:fs';

const rules = [
  ['slop-gradient-hero', (h) => /\.hero\s*\{[^}]*linear-gradient/s.test(h), 'hero 用了渐变背景'],
  ['slop-font-inter', (h) => /font-family\s*:[^;]*\bInter\b/.test(h), '品牌字体用了 Inter'],
  ['slop-center-hero', (h) => /\.hero\s*\{[^}]*text-align\s*:\s*center/s.test(h) && /class="hero"/.test(h), 'Hero 居中排布'],
  ['slop-three-cards', (h) => (h.match(/class="card"/g) || []).length === 3, '恰好三张等宽卡片'],
  ['slop-emoji-icon', (h) => /\p{Extended_Pictographic}/u.test(h), '用 emoji 当功能图标'],
  ['prod-transition-all', (h) => /transition\s*:\s*all\b/.test(h), 'transition: all 过渡所有属性'],
  ['prod-no-reduced-motion', (h) => /(animation|transition)\s*:/.test(h) && !/prefers-reduced-motion/.test(h), '有动效但没有 reduced-motion 兜底'],
  ['prod-touch-target', (h) => {
    const btn = h.match(/\.btn\s*\{([^}]*)\}/s);
    const px = btn && btn[1].match(/(?:^|[;{\s])height\s*:\s*(\d+)px/);
    return Boolean(px) && Number(px[1]) < 44;
  }, '按钮高度小于 44px'],
];

let failed = 0;
for (const file of process.argv.slice(2)) {
  const html = readFileSync(file, 'utf8');
  const hits = rules.filter(([, match]) => match(html));
  console.log(`文件: ${file}`);
  console.log(`检查 ${rules.length} 条规则，命中 ${hits.length} 条`);
  for (const [id, , desc] of hits) console.log(`  ✗ ${id}  ${desc}`);
  failed += hits.length;
}
process.exitCode = failed ? 1 : 0;