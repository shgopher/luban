import re
from pathlib import Path

AUDIT = Path('/Users/shgopher/Desktop/family/luban/.audit/29.6-事件风暴工作坊-首读-2026-12-13.md')
lines = AUDIT.read_text(encoding='utf-8').splitlines()

answers = {}
for i, line in enumerate(lines):
    m = re.match(r'- \[[ x]\] (T\d+|T\+\d+) · ', line)
    if not m:
        continue
    for j in range(i + 1, min(i + 4, len(lines))):
        am = re.match(r'\s*▸ 答：(.*)', lines[j])
        if am:
            answers[m.group(1)] = am.group(1)
            break

old_to_new = {
    1: 1, 2: 2, 3: 3, 4: 4, 5: 5,
    13: 8, 19: 9, 6: 10, 7: 11, 8: 12, 9: 13, 10: 14, 11: 15, 12: 16,
    14: 17, 15: 18,
    17: 19, 18: 20, 19: 21, 20: 22, 21: 23, 22: 24, 23: 25, 24: 26, 25: 27,
    26: 28, 27: 29, 28: 30, 29: 31, 30: 32, 31: 33,
    32: 34, 33: 35, 34: 36, 35: 37, 36: 38, 37: 39,
    38: 43, 39: 44, 40: 45, 41: 46, 42: 47, 43: 48,
    44: 52, 45: 53, 46: 54, 47: 55, 48: 56, 49: 57, 50: 58,
}
# 逐项按当前卷子的题号写死，避免顺序错位
new_answers = {
    1: answers['T1'], 2: answers['T2'], 3: answers['T3'], 4: answers['T4'], 5: answers['T5'],
    6: 'ok · 判据：L19 写 `orders` 是一张表的名字，这张表存放一行行订单记录。',
    7: 'ok · 判据：L19 写 `status` 这一列存的正是订单当前状态。',
    8: answers['T13'],
    9: 'ok · 判据：L19 写“一列存同一种属性”，L29 又把墙上的列定义为同一时刻的贴纸。',
    10: answers['T6'], 11: answers['T7'], 12: answers['T8'], 13: answers['T9'],
    14: answers['T10'], 15: answers['T11'], 16: answers['T12'],
    17: answers['T14'], 18: answers['T15'],
    19: answers['T17'], 20: answers['T18'], 21: answers['T19'], 22: answers['T20'],
    23: answers['T21'], 24: answers['T22'], 25: answers['T23'], 26: answers['T24'], 27: answers['T25'],
    28: answers['T26'], 29: answers['T27'], 30: answers['T28'], 31: answers['T29'], 32: answers['T30'], 33: answers['T31'],
    34: answers['T32'], 35: answers['T33'], 36: answers['T34'], 37: answers['T35'], 38: answers['T36'],
    39: answers['T37'],
    40: 'ok · 判据：L190 把 `go build -o bin/principle ./principle` 写成生成 `./bin/principle` 的编译命令。',
    41: 'ok · 判据：L190 写 `./bin/principle` 和 `go run ./principle` 算的是同一段代码。',
    42: 'ok · 判据：L190 写用二进制是为了让回显里没有 `go run` 附带的编译噪声。',
    43: answers['T38'], 44: answers['T39'], 45: answers['T40'], 46: answers['T41'], 47: answers['T42'], 48: answers['T43'],
    49: 'ok · 判据：L229 写 `STRICT=1` 时跑严格检查，有告警就失败。',
    50: 'ok · 判据：L229 写 `STRICT=0` 时自动加 `-dry-run`，只报告不拦截。',
    51: 'ok · 判据：L229 把 STRICT 作为 ci.sh 的开关：1 拦截、0 只报告，含义就在同一句里。',
    52: answers['T44'], 53: answers['T45'], 54: answers['T46'], 55: answers['T47'],
    56: answers['T48'], 57: answers['T49'], 58: answers['T50'],
}

out = []
skip = set()
for i, line in enumerate(lines):
    if i in skip:
        continue
    m = re.match(r'- \[[ x]\] (T\d+) · ', line)
    if not m:
        out.append(line)
        continue
    n = int(m.group(1)[1:])
    if n not in new_answers:
        out.append(line)
        continue
    out.append(line.replace('- [ ]', '- [x]'))
    for j in range(i + 1, min(i + 4, len(lines))):
        if re.match(r'\s*▸ 答：', lines[j]):
            out.append('    ▸ 答：' + new_answers[n])
            skip.add(j)
            break
    else:
        raise SystemExit(f'no slot T{n}')

AUDIT.write_text('\n'.join(out) + '\n', encoding='utf-8')
print('remapped 58 T answers')
