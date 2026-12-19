// 73.10 原理版：桌面端自动更新状态机，只用 Node 内置模块。
// 做的事：读清单 → 比版本（禁降级）→ 验签名（Ed25519）→ 下到暂存区 → 验哈希（sha256）→ 原子切换 → 健康检查失败回滚。
// 跑法：node principle/updater.mjs
import { createHash, generateKeyPairSync, sign, verify } from 'node:crypto'
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, renameSync, rmSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const root = mkdtempSync(join(tmpdir(), 'luban-updater-'))
const dataDir = join(root, 'userData')
mkdirSync(dataDir, { recursive: true })

// ---------------------------------------------------------------- 两版安装包（就是两坨字节）
const payloads = {
  '1.0.0': Buffer.from('luban-desktop-app v1.0.0 build 2026-12-01\n'.repeat(64)),
  '1.1.0': Buffer.from('luban-desktop-app v1.1.0 build 2026-12-19\n' + 'x'.repeat(400)).subarray(0, 2048),
  '1.0.9': Buffer.from('luban-desktop-app v1.0.9 (旧版，用来测降级)\n'.repeat(10)),
}
const { publicKey, privateKey } = generateKeyPairSync('ed25519')

const sha256 = (buf) => createHash('sha256').update(buf).digest('hex')
const parse = (v) => v.split('.').map(Number)
const cmp = (a, b) => { const x = parse(a), y = parse(b); return x[0] - y[0] || x[1] - y[1] || x[2] - y[2] }
const signManifest = (version, payload) => {
  const digest = sha256(payload)
  const sig = sign(null, Buffer.from(`${version}|${digest}`), privateKey).toString('hex')
  return { version, size: payload.length, sha256: digest, sig }
}

// ---------------------------------------------------------------- 更新器
class Updater {
  constructor({ dataDir, publicKey, appVersion }) {
    this.dataDir = dataDir
    this.publicKey = publicKey
    this.current = { version: appVersion, dir: this.materialize(appVersion) }
    this.writes = 0     // 指针切换次数
    this.log = []
  }
  materialize(version) {
    const dir = join(this.dataDir, 'versions', version)
    mkdirSync(dir, { recursive: true })
    writeFileSync(join(dir, 'app.txt'), readFileSync(join(this.dataDir, 'seed', version)))
    return dir
  }
  // 检查并应用一次更新。返回 { applied, reason }
  async apply(manifest, fetchPayload) {
    if (cmp(manifest.version, this.current.version) <= 0) return { applied: false, reason: `版本不更新（${manifest.version} <= ${this.current.version}），拒绝降级/重装` }
    const ok = verify(null, Buffer.from(`${manifest.version}|${manifest.sha256}`), this.publicKey, Buffer.from(manifest.sig, 'hex'))
    if (!ok) return { applied: false, reason: 'manifest 签名无效，拒绝' }
    const buf = await fetchPayload(manifest)
    const got = sha256(buf)
    if (got !== manifest.sha256) return { applied: false, reason: `哈希不符（期望 ${manifest.sha256.slice(0, 8)}… 实得 ${got.slice(0, 8)}…），拒绝` }
    const stage = join(this.dataDir, 'staging', manifest.version)
    mkdirSync(stage, { recursive: true })
    writeFileSync(join(stage, 'app.txt'), buf)
    const target = join(this.dataDir, 'versions', manifest.version)
    mkdirSync(target, { recursive: true })
    writeFileSync(join(target, 'app.txt'), buf)
    // 原子切换：写临时指针文件再 rename（同一文件系统上 rename 是原子的）
    const pointer = join(this.dataDir, 'current.json')
    writeFileSync(pointer + '.tmp', JSON.stringify({ version: manifest.version, dir: target }))
    renameSync(pointer + '.tmp', pointer)
    this.writes++
    const prev = this.current
    this.current = { version: manifest.version, dir: target }
    this.log.push(`switch ${prev.version} -> ${manifest.version}`)
    return { applied: true, prev, reason: 'ok' }
  }
  // 健康检查失败（新版本起不来）：把指针拨回上一个版本
  rollback(prev) {
    const pointer = join(this.dataDir, 'current.json')
    writeFileSync(pointer + '.tmp', JSON.stringify({ version: prev.version, dir: prev.dir }))
    renameSync(pointer + '.tmp', pointer)
    this.writes++
    this.current = prev
    this.log.push(`rollback -> ${prev.version}`)
  }
}

// 造出现场：seed 里的两版“安装包”
mkdirSync(join(dataDir, 'seed'), { recursive: true })
for (const [v, buf] of Object.entries(payloads)) {
  writeFileSync(join(dataDir, 'seed', v), buf)
}
const up = new Updater({ dataDir, publicKey, appVersion: '1.0.0' })
const payloadServer = (v) => async (m) => payloads[v] // 假装从 CDN 下到 v 的字节

console.log('== 1. 正常升级 1.0.0 -> 1.1.0 ==')
{
  const m = signManifest('1.1.0', payloads['1.1.0'])
  const r = await up.apply(m, payloadServer('1.1.0'))
  console.log(`applied=${r.applied} reason=${r.reason} current=${up.current.version} 包体=${m.size} B sha256=${m.sha256.slice(0, 12)}…`)
}

console.log('== 2. 降级 1.1.0 -> 1.0.9（旧但版本号更小？这里拿 1.0.9 试） ==')
{
  const m = signManifest('1.0.9', payloads['1.0.9'])
  const r = await up.apply(m, payloadServer('1.0.9'))
  console.log(`applied=${r.applied} reason=${r.reason} current=${up.current.version}`)
}

console.log('== 3. 清单被篡改（签名对不上） ==')
{
  const m = signManifest('1.2.0', payloads['1.1.0'])
  m.sig = 'ab'.repeat(32) // 攻击者没有私钥，随手写一个签名
  const r = await up.apply(m, payloadServer('1.1.0'))
  console.log(`applied=${r.applied} reason=${r.reason} current=${up.current.version}`)
}

console.log('== 4. 下载到的包被篡改（哈希对不上） ==')
{
  const m = signManifest('1.2.0', payloads['1.1.0'])   // 签名是好的（清单指向 1.1.0 的哈希）
  const tampered = Buffer.from(payloads['1.1.0']); tampered[0] ^= 0xff // 路上被人改了一个字节
  const r = await up.apply(m, async () => tampered)
  console.log(`applied=${r.applied} reason=${r.reason} current=${up.current.version}`)
}

console.log('== 5. 新版本起不来（健康检查失败）→ 回滚 ==')
{
  const m = signManifest('1.2.0', payloads['1.1.0'])
  const r = await up.apply(m, payloadServer('1.1.0'))
  const prev = r.prev
  console.log(`升级 applied=${r.applied} current=${up.current.version}`)
  // 模拟：启动后 3 秒内没写出 healthy 标记
  const healthy = existsSync(join(up.current.dir, 'healthy'))
  if (!healthy) up.rollback(prev)
  console.log(`健康检查通过=${healthy} → 回滚后 current=${up.current.version} 指针切换总次数=${up.writes}`)
}

console.log(`最终状态：current=${up.current.version} 指针切换次数=${up.writes} 轨迹=${up.log.join(' | ')}`)
rmSync(root, { recursive: true, force: true })