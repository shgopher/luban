#!/usr/bin/env python3
"""DataFrame 上手：从文本读数 -> 建表 -> 分组聚合 -> SQL 查询。"""
import sys
from pyspark.sql import SparkSession

if len(sys.argv) < 2:
    print("usage: dataframe.py <input-path>", file=sys.stderr)
    sys.exit(2)

spark = SparkSession.builder.appName("DataFrameBasics").getOrCreate()
spark.sparkContext.setLogLevel("ERROR")

# 文本文件一行变一列 value
df = spark.read.text(sys.argv[1])

# 用 Spark SQL 拆词、摊平、按词分组计数——和 RDD 版是同一份数据
df.createOrReplaceTempView("lines")
result = spark.sql("""
    SELECT word, count(*) AS cnt
    FROM (
        SELECT explode(split(value, ' ')) AS word FROM lines
    ) t
    WHERE word != ''
    GROUP BY word
    ORDER BY word
""")

print("=== DataFrame schema ===")
df.printSchema()
print("=== row count ===", df.count())
print("=== group-by result ===")
for row in result.collect():
    print("DF\t%s\t%d" % (row["word"], row["cnt"]))

spark.stop()
