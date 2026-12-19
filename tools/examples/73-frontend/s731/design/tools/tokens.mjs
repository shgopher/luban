// 设计系统治理三件事，纯 Node：
//   1) tokens.json → CSS 变量 + JS 常量（单一事实来源，产物写到 out/）
//   2) 对比度体检：按 WCAG 2.x 算前景/背景对比度，低于 4.5 的标 FAIL
//   3) 组件漂移检查：组件里写死的 hex 色值（应该用 token）、用了 tokens 里没有的 var(--x)
// 跑法：node tools/tokens.mjs
import { readFileSync, writeFileSync, mkdirSync, readdirSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const root = join(here, '..')
const tokens = JSON.parse(readFileSync(join(root, 'tokens.json'), 'utf8'))

// ---- 1) 拍平 + 生成
const kebab = (s) => s.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase()
const flat = {}
for (const [group, obj] of Object.entries(tokens)) {
  if (group === 'contrastPairs') continue
  for (const [k, v] of Object.entries(obj)) flat[`--${group}-${kebab(k)}`] = v
}
mkdirSync(join(root, 'out'), { recursive: true })
writeFileSync(join(root, 'out', 'tokens.css'), ':root {\n' + Object.entries(flat).map(([k, v]) => `  ${k}: ${v};`).join('\n') + '\n}\n')
writeFileSync(join(root, 'out', 'tokens.js'), 'export const tokens = ' + JSON.stringify(flat, null, 2) + '\n')
console.log(`== 1. 生成 ==\ntokens.json 拍平为 ${Object.keys(flat).length} 个 CSS 变量 → out/tokens.css / out/tokens.js`)

// ---- 2) WCAG 对比度
const hex2rgb = (h) => { const x = h.replace('#', ''); return [0, 2, 4].map((i) => parseInt(x.slice(i, i + 2), 16) / 255) }
const lum = (hex) => { const [r, g, b] = hex2rgb(hex).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)); return 0.2126 * r + 0.7152 * g + 0.0722 * b }
const contrast = (a, b) => { const [l1, l2] = [lum(a), lum(b)].sort((x, y) => y - x); return (l1 + 0.05) / (l2 + 0.05) }
const getColor = (path) => path.split('.').reduce((o, k) => o[k], tokens)
console.log('== 2. 对比度（WCAG AA 正文要求 ≥ 4.5） ==')
let fail = 0
for (const p of tokens.contrastPairs) {
  const ratio = contrast(getColor(p.fg), getColor(p.bg))
  const ok = ratio >= p.min
  if (!ok) fail++
  console.log(`${ok ? 'PASS' : 'FAIL'} ${ratio.toFixed(2)}  ${p.name}  (${getColor(p.fg)} on ${getColor(p.bg)}, 门槛 ${p.min})`)
}
console.log(`对比度：${tokens.contrastPairs.length} 对里 ${fail} 对不达标`)

// ---- 3) 组件漂移检查
const compDir = join(root, 'components')
const files = readdirSync(compDir).filter((f) => f.endsWith('.css'))
console.log('== 3. 组件漂移检查 ==')
let rawTotal = 0
let undefinedTotal = 0
for (const f of files) {
  // 注释里的例子不算违规：先把 /* … */ 换成等长空格（保留行号）
  const src = readFileSync(join(compDir, f), 'utf8').replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
  const lines = src.split('\n')
  const rawHits = []
  const undefHits = []
  lines.forEach((line, i) => {
    for (const m of line.matchAll(/#[0-9a-fA-F]{3,8}\b/g)) rawHits.push(`L${i + 1}:${m[0]}`)
    for (const m of line.matchAll(/var\((--[a-z0-9-]+)\)/g)) if (!(m[1] in flat)) undefHits.push(`L${i + 1}:${m[1]}`)
  })
  rawTotal += rawHits.length
  undefinedTotal += undefHits.length
  console.log(`${f}: 写死色值 ${rawHits.length} 处 [${rawHits.join(', ')}]；未定义变量 ${undefHits.length} 处 [${undefHits.join(', ')}]`)
}
console.log(`合计：${files.length} 个组件文件，写死色值 ${rawTotal} 处，未定义变量 ${undefinedTotal} 处`)
