#!/usr/bin/env python3
"""经典 WordCount：flatMap -> map -> reduceByKey -> collect。"""
import sys
from pyspark import SparkContext

if len(sys.argv) < 2:
    print("usage: wordcount.py <input-path>", file=sys.stderr)
    sys.exit(2)

sc = SparkContext(appName="WordCount")
sc.setLogLevel("ERROR")

lines = sc.textFile(sys.argv[1])
counts = (
    lines.flatMap(lambda line: line.split(" "))   # 每行拆成单词
         .map(lambda w: (w, 1))                    # 每个单词记 1 次
         .reduceByKey(lambda a, b: a + b)          # 同单词相加
)

# 排序后再打印，保证每次输出顺序一致，便于对数
for word, n in sorted(counts.collect()):
    print("WORDCOUNT\t%s\t%d" % (word, n))

sc.stop()
