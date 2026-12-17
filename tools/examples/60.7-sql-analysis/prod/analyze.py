#!/usr/bin/env python3
"""生产版：MySQL 取数 → pandas 清洗 → efficient_apriori 关联规则。"""
import os

import pandas as pd
import sqlalchemy as sa
from efficient_apriori import apriori

url = os.environ.get("MYSQL_URL", "mysql+pymysql://root:pass@luban607-mysql:3306/wucai")
engine = sa.create_engine(url)
df = pd.read_sql_query("SELECT `Transaction`, Item FROM bread_basket", engine)
print(f"raw_rows={len(df)} raw_orders={df['Transaction'].nunique()}")

df["Item"] = df["Item"].str.lower()
df = df[df["Item"] != "none"]
print(f"clean_rows={len(df)} clean_orders={df['Transaction'].nunique()}")

# 每笔订单一个 set；Apriori 按订单算支持度
transactions = list(df.groupby("Transaction")["Item"].agg(lambda x: set(x)))
print(f"transactions={len(transactions)}")

itemsets, rules = apriori(transactions, min_support=0.02, min_confidence=0.5)
print(f"min_support=0.02 min_confidence=0.5")
print(f"itemsets_1={len(itemsets[1])} itemsets_2={len(itemsets[2])} rules={len(rules)}")
for i, r in enumerate(rules[:5], 1):
    print(f"rule{i}: {r.lhs} -> {r.rhs} support={r.support:.4f} confidence={r.confidence:.4f} lift={r.lift:.2f}")