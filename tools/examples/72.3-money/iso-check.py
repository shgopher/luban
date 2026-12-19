#!/usr/bin/env python3
"""72.3 实测 D：SIX 官方 ISO 4217 表 vs CLDR fractions 交叉比对。

只读 raw/ 下两份原件，不联网；输出按币种去重后的分布与冲突项。
"""
import collections
import xml.etree.ElementTree as ET

r = ET.parse("raw/iso4217-list-one.xml").getroot()
print("SIX 官方文件", r.attrib)
rows = [(e.findtext("Ccy") or "").strip() for e in r.iter("CcyNtry")]
units = {}
for e in r.iter("CcyNtry"):
    c = (e.findtext("Ccy") or "").strip()
    m = (e.findtext("CcyMnrUnts") or "").strip()
    if c:
        units[c] = m
print("CcyNtry 行数 =", len(rows), "；有币种代码的行 =", sum(1 for x in rows if x), "；去重币种数 =", len(units))
print("按币种去重的 minor units 分布 =", dict(collections.Counter(units.values())))

cldr = ET.parse("raw/cldr-supplementalData.xml").getroot()
frac = {}
for info in cldr.iter("info"):
    cur = (info.get("iso4217") or "").strip()
    if cur:
        frac[cur] = (info.get("digits"), info.get("cashDigits"), info.get("cashRounding"))
print("CLDR fractions 条数 =", len(frac))
conf = [(c, units[c], frac[c]) for c in sorted(units)
        if c in frac and frac[c][0] != units[c] and units[c] != "N.A."]
print("ISO 与 CLDR digits 冲突项 =", len(conf))
for c, i, f in conf:
    print("|", c, "|", i, "|", f[0], "|", f[2], "|")
print("cashRounding 样例:", {c: frac[c][2] for c in ["CAD", "CHF", "DKK", "HUF", "MRU"] if c in frac})