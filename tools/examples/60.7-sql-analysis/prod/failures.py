#!/usr/bin/env python3
"""生产版失败路径复现：不转 set（重复商品）与不过滤 NONE。"""
import pandas as pd
import sqlalchemy as sa
from efficient_apriori import apriori

engine = sa.create_engine("mysql+pymysql://root:pass@luban607-mysql:3306/wucai")
df = pd.read_sql_query("SELECT `Transaction`, Item FROM bread_basket", engine)
df["Item"] = df["Item"].str.lower()

# A) 不转 set：每笔订单直接传 list（保留重复商品）
dup_tx = list(df[df["Item"] != "none"].groupby("Transaction")["Item"].apply(list))
print("A no-set: transactions=", len(dup_tx))
print("A sample with dup:", next(t for t in dup_tx if len(t) != len(set(t))))
try:
    itemsets, rules = apriori(dup_tx, min_support=0.02, min_confidence=0.5)
    print("A no-set result: itemsets_1=%d itemsets_2=%d rules=%d" % (len(itemsets[1]), len(itemsets[2]), len(rules)))
except Exception as e:
    print("A no-set error:", type(e).__name__, str(e)[:160])

# B) 不过滤 NONE
tx_none = list(df.groupby("Transaction")["Item"].agg(lambda x: set(x)))
itemsets, rules = apriori(tx_none, min_support=0.02, min_confidence=0.5)
none_rules = [r for r in rules if "none" in r.lhs or "none" in r.rhs]
print("B with-none: itemsets_1=%d itemsets_2=%d rules=%d none_rules=%d" % (
    len(itemsets[1]), len(itemsets[2]), len(rules), len(none_rules)))
for r in rules[:8]:
    print("  rule:", r)