// 前端质量门禁：三层，任何一层 FAIL 就 exit 1（CI 里就是拦住合并）
//   1) 单元测试：node --test 跑 tests/*.test.mjs（Node 22 内置，不用装框架）
//   2) 体积预算：每个源文件 gzip 后字节数 ≤ budget.json 里的预算
//   3) 禁用模式：src 里不许出现 console.log
// 跑法：node tools/gate.mjs
import { spawnSync } from 'node:child_process'
import { readFileSync, readdirSync } from 'node:fs'
import { gzipSync } from 'node:zlib'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const budget = JSON.parse(readFileSync(join(root, 'budget.json'), 'utf8'))
let failed = 0

// ---- 1) 单元测试
const t = spawnSync(process.execPath, ['--test', ...readdirSync(join(root, 'tests')).map((f) => join(root, 'tests', f))], { encoding: 'utf8' })
const out = (t.stdout || '') + (t.stderr || '')
const pass = Number((out.match(/# pass (\d+)/) || [])[1] || 0)
const fail = Number((out.match(/# fail (\d+)/) || [])[1] || 0)
console.log(`== 1. 单元测试 ==\n通过 ${pass}，失败 ${fail}，退出码 ${t.status}`)
if (fail > 0) {
  failed++
  for (const line of out.split('\n').filter((l) => l.includes('not ok'))) console.log('  ' + line.trim())
}

// ---- 2) 体积预算（gzip 后）
console.log('== 2. 体积预算（gzip 后） ==')
for (const [file, limit] of Object.entries(budget.budgets)) {
  const gz = gzipSync(readFileSync(join(root, file)), { level: 9 }).length
  const ok = gz <= limit
  if (!ok) failed++
  console.log(`${ok ? 'PASS' : 'FAIL'} ${file} ${gz} B / 预算 ${limit} B（${ok ? '余 ' + (limit - gz) : '超 ' + (gz - limit)} B）`)
}

// ---- 3) 禁用模式
console.log('== 3. 禁用模式 ==')
let bannedHits = 0
for (const f of readdirSync(join(root, 'src'))) {
  const lines = readFileSync(join(root, 'src', f), 'utf8').split('\n')
  const hits = lines.map((l, i) => (l.includes('console.log') ? `L${i + 1}` : null)).filter(Boolean)
  if (hits.length) { bannedHits += hits.length; console.log(`FAIL src/${f} 出现 ${budget.banned.join(',')} ${hits.length} 处 [${hits.slice(0, 5).join(', ')}${hits.length > 5 ? ' …' : ''}]`) }
  else console.log(`PASS src/${f} 无禁用模式`)
}
if (bannedHits) failed++

console.log(`门禁结论：${failed === 0 ? '通过' : `不通过（${failed} 层失败）`}，exit=${failed === 0 ? 0 : 1}`)
process.exit(failed === 0 ? 0 : 1)
