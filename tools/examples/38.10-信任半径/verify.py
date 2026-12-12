import json

raw = open('/Users/shgopher/Desktop/family/luban/yarn.lock', encoding='utf-8').read().split('\n')
entries = []
cur = None
inDeps = False
for line in raw:
    if line == '':
        cur = None
        continue
    if not line.startswith(' '):
        cur = {'idx': len(entries), 'keys': [], 'version': '', 'deps': {}}
        header = line[:-1] if line.endswith(':') else line
        for k in header.split(', '):
            cur['keys'].append(k.strip('"'))
        entries.append(cur)
        inDeps = False
        continue
    t = line.strip()
    if t in ('dependencies:', 'optionalDependencies:'):
        inDeps = True
        continue
    if inDeps and line.startswith('    '):
        parts = t.strip('"').split(' ', 1)
        if len(parts) == 2:
            cur['deps'][parts[0]] = parts[1].strip().strip('"')
        continue
    if t.startswith('version '):
        cur['version'] = t[len('version '):].strip('"')
    inDeps = False

byKey = {}
names = {}
for e in entries:
    for k in e['keys']:
        byKey[k] = e
    name = e['keys'][0]
    i = name.rfind('@')
    if i > 0:
        name = name[:i]
    names.setdefault(name, []).append(e['version'])

pkg = json.load(open('/Users/shgopher/Desktop/family/luban/package.json', encoding='utf-8'))
direct = {}
for k, v in pkg.get('dependencies', {}).items():
    direct[k] = v
for k, v in pkg.get('devDependencies', {}).items():
    direct[k] = v

depth = {}
queue = []
for n, r in direct.items():
    key = n + '@' + r
    if key in byKey:
        e = byKey[key]
        if e['idx'] not in depth:
            depth[e['idx']] = 1
            queue.append(e)
    else:
        print('  ⚠ 直接依赖 %s@%s 在 lock 里找不到精确条目' % (n, r))

while queue:
    e = queue.pop(0)
    for n, r in e['deps'].items():
        ne = byKey.get(n + '@' + r)
        if ne is not None and ne['idx'] not in depth:
            depth[ne['idx']] = depth[e['idx']] + 1
            queue.append(ne)

dist = {}
reach = set()
maxd = 0
for idx, d in depth.items():
    dist[d] = dist.get(d, 0) + 1
    maxd = max(maxd, d)
    for k in entries[idx]['keys']:
        i = k.rfind('@')
        if i > 0:
            reach.add(k[:i])

deep = sum(v for d, v in dist.items() if d >= 5)

print('\n【一】规模：声明的 vs 实际会被拉进来的')
print('package.json 直接声明   %d 个（含 devDependencies）' % len(direct))
print('lock 里的条目           %d 个（去重后的 name@range）' % len(entries))
print('可达的唯一包名         %d 个 → 传递依赖 %d 个' % (len(reach), len(reach) - len(direct)))
print('信任半径               %.1f 个包 / 每个直接依赖' % (len(reach) / len(direct)))

print('\n【二】深度分布：你在哪一层之后就没看过它的代码')
print('%-8s %8s' % ('层数', '包数'))
for d in range(1, maxd + 1):
    print('%-8d %8d' % (d, dist.get(d, 0)))
print('≥5 层的包            %d 个（占可达 %.1f%%）' % (deep, deep / len(depth) * 100))

print('\n【三】同一包的多个版本共存（升级/清理时最容易漏的地方）')
multi = []
for n, v in names.items():
    if len(v) > 1:
        multi.append((n, v))
def sk(x):
    return (-len(x[1]), x[0])
multi.sort(key=sk)
print('多版本共存的包 %d 个 / 唯一包名 %d 个' % (len(multi), len(names)))
for name, vers in multi[:5]:
    print('  %-24s %d 个版本：%s' % (name, len(vers), ' / '.join(vers)))

print('\n【四】lock 里存在、但依赖图到不了的条目（死条目 / optional 未装）')
print('不可达条目 %d 个（占 lock %.1f%%）' % (len(entries) - len(depth), (len(entries) - len(depth)) / len(entries) * 100))
