from pathlib import Path

p = Path('/Users/shgopher/Desktop/family/luban/.audit/fill_103_v2.py')
s = p.read_text()

s = s.replace(
    " 'B12': '反模式三列给可执行解法，三条铁律与关联块收尾，自检五题考判断而非复述。',",
    " 'B12': '生产版判据表把三组回显翻译成动作；反模式三列给可执行解法。',\n"
    " 'B13': '三条铁律与关联块收尾，自检五题考判断而非复述。',",
)

extra = {
    '列': 'L15 的「列」出现在「队列深了延迟涨」里，是「队列」一词的一部分，不是独立的数据库列概念；L45 已把队列深度定义为同一时刻在途的请求数。',
    '行': 'L39「写成一行」的「行」是日常量词，非命令行或数据库行；本节未把它当概念使用。',
    '截断': 'L49 写「截断指取上限、把超出的部分砍掉，这里就是把 160000 压到 20000」，给三步数值。',
    'solve': 'L116 写「核心逻辑写在 solve 函数里，只有四步」并逐条列出，L128 代码里函数名同名。',
    '--output-format=json': 'L169 写「换一个版本，--output-format=json 的字段名可能变」，L179 说明它输出 JSON 供解析。',
    'CPU': 'L168 写「1 vCPU」，CPU 是中央处理器的通用缩写，L168 给具体核数并说明并发能力有限。',
    'json.loads': 'L179 写「Python 的 json.loads 会在第一行的提示文字上报错」，说明它用来解析 JSON 字符串。',
    'jobs[0].read': 'L179 写「从 jobs[0].read 里取 iops、bw、clat_ns.percentile 解析出来」，指明 fio JSON 的读数路径。',
    'bw': 'L179 写「从 jobs[0].read 里取 iops、bw、clat_ns.percentile」，bw 是 fio 的吞吐字段，L181-L185 回显里对应 MB/s 那列。',
    'clat_ns.percentile': 'L179 写「取 clat_ns.percentile 解析出来」，L98 已解释 clat 是完成延迟，L101 给 p50/p99 具体值。',
    '--ioengine': 'L204 写「--rw、--bs、--iodepth、--ioengine 四个开关缺一个，数字就失去可比性」，L169 解释它指定异步 IO 引擎。',
    'fio: failed parsing rw=notarealmode': 'L208 原样引用该报错串，L196 回显同样文本，退出码 1。',
    'N=3': 'L238 写「目标 60000 IOPS、单盘 20000，就要 N=3」，给出条带数算式与具体值。',
    '铁律': 'L255 同名 H2，L256 叙述说明三句分别对应三个数、一次选型、一次验证。',
}
lines = ''.join("    %r: %r,\n" % (k, v) for k, v in extra.items())
marker = " 'N ≥ 2000 ÷ 500 = 4':"
if marker not in s:
    raise SystemExit('marker missing')
s = s.replace(marker, lines + marker, 1)
p.write_text(s)
print('patched', len(extra), 'terms + B13')
