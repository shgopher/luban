#!/usr/bin/env python3
"""61.4 生产版：在 Spark 3.5.10 上复现数据倾斜、验证治理手段的真实分区指标。

输入与原理版同一套确定性参数（200000 条、3000 个 key、Zipf alpha=1.3、seed=42）。
每个场景用 mapPartitionsWithIndex 在 Spark task 内部汇总该分区的行数，
再在 driver 打印 max / avg / 倾斜比（max/avg）——等价于 Spark UI 里看 Shuffle Read Records 分布。
"""
import argparse
import bisect
from collections import Counter

from pyspark.sql import SparkSession

RECORDS = 200000
KEY_COUNT = 3000
ALPHA = 1.3
PARTITIONS = 10
SEED = 42
SALT_SEED = 20261218


class LCG:
    """与 Go 原理版同一组常数的 64 位线性同余发生器。"""

    def __init__(self, state):
        self.state = state

    def float(self):
        self.state = (self.state * 6364136223846793005 + 1442695040888963407) & ((1 << 64) - 1)
        return (self.state >> 11) / float(1 << 53)


def zipf_cdf():
    weights = [(i + 1) ** (-ALPHA) for i in range(KEY_COUNT)]
    total = sum(weights)
    acc = 0.0
    cdf = []
    for w in weights:
        acc += w / total
        cdf.append(acc)
    cdf[-1] = 1.0
    return cdf


def build_data():
    cdf = zipf_cdf()
    rng = LCG(SEED)
    salt10_rng = LCG(SALT_SEED)
    keys, salt10 = [], []
    for _ in range(RECORDS):
        rank = bisect.bisect_left(cdf, rng.float())
        keys.append("k%04d" % rank)
        salt10.append(int(salt10_rng.float() * 10))
    return keys, salt10


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--mode", choices=["full", "baseline"], default="full")
    args = parser.parse_args()

    spark = (
        SparkSession.builder
        .appName("luban-61.4-skew")
        .master("local[1]")
        .config("spark.driver.memory", "512m")
        .config("spark.sql.shuffle.partitions", str(PARTITIONS))
        .config("spark.sql.adaptive.enabled", "false")
        .config("spark.sql.autoBroadcastJoinThreshold", "-1")
        .getOrCreate()
    )
    sc = spark.sparkContext
    sc.setLogLevel("ERROR")

    keys, salt10 = build_data()
    counts = Counter(keys)
    top_key, top_count = counts.most_common(1)[0]
    print("Spark 版本：%s" % sc.version)
    print("输入校验：records=%d distinct_keys=%d top_key=%s top_count=%d (%.1f%%)" % (
        len(keys), len(counts), top_key, top_count, top_count * 100.0 / len(keys)))

    pairs = list(zip(keys, [1] * RECORDS))
    rdd = sc.parallelize(pairs, 4)

    def stat(loads):
        total = sum(loads)
        avg = total / float(len(loads)) if loads else 0.0
        mx = max(loads) if loads else 0
        return total, mx, avg, ((mx / avg) if avg else 0.0)

    def print_loads(label, loads):
        total, mx, avg, ratio = stat(loads)
        print("[%s] 分区数=%d 总计=%d 各分区=%s" % (label, len(loads), total, loads))
        print("  max=%d avg=%.0f ratio(max/avg)=%.2fx" % (mx, avg, ratio))

    def load_summary(label, pair_rdd):
        """pair_rdd 的元素是 (key, 该 key 的行数)，在每个 reduce 分区内做两项统计：
        分组后 key 条数（map 端预聚合后真正 shuffle 的记录数）与分组前原始行数和。"""
        def summarize(i, it):
            rows = recs = 0
            for _, v in it:
                rows += v
                recs += 1
            return [(i, rows, recs)]
        parts = pair_rdd.mapPartitionsWithIndex(summarize).collect()
        parts.sort()
        rows = [v for _, v, _ in parts]
        recs = [c for _, _, c in parts]
        print("[%s] 分区数=%d 原始行数合计=%d" % (label, len(parts), sum(rows)))
        for name, arr in (("分组后 key 条数", recs), ("分组前原始行数和", rows)):
            total, mx, avg, ratio = stat(arr)
            print("  %s=%s max=%d avg=%.0f ratio=%.2fx" % (name, arr, mx, avg, ratio))
        return recs

    def rows_per_partition(label, row_df):
        parts = row_df.rdd.mapPartitionsWithIndex(
            lambda i, it: [(i, sum(1 for _ in it))]).collect()
        parts.sort()
        loads = [v for _, v in parts]
        print_loads(label, loads)
        return sum(loads)

    if args.mode == "baseline":
        # 回退验证：不加盐，按原 key 聚合，答案应与加盐两阶段一致。
        result = rdd.reduceByKey(lambda a, b: a + b, PARTITIONS).collect()
        total = sum(v for _, v in result)
        print("回退模式（不加盐）reduceByKey：distinct_keys=%d total=%d top_key=%s count=%d" % (
            len(result), total, top_key, dict(result)[top_key]))
        sc.stop()
        return

    # 1) 基线：groupByKey 没有 map 端合并，200000 条原样 shuffle，热 key 全压在一个 task。
    directed = rdd.groupByKey(PARTITIONS).mapValues(len).persist()
    load_summary("基线 groupByKey（未加盐）", directed)
    direct_map = dict(directed.collect())
    print("  校验：top_key 总行数=%d" % direct_map[top_key])

    # 2) map 端预聚合：reduceByKey 先在每个输入分区局部合并，shuffle 记录数大幅减少。
    pre = rdd.reduceByKey(lambda a, b: a + b, PARTITIONS).persist()
    load_summary("map 端预聚合 reduceByKey", pre)
    print("  shuffle 写出的 key 数=%d（输入记录数=%d）" % (pre.count(), RECORDS))

    # 3) 加盐 10：key -> key#0..9，先按加盐 key 聚合，再按原 key 二次合并。
    salted_rdd = sc.parallelize(
        [("%s#%d" % (k, s), 1) for k, s in zip(keys, salt10)], 4)
    salted_grouped = salted_rdd.groupByKey(PARTITIONS).mapValues(len).persist()
    load_summary("加盐 10 后 groupByKey", salted_grouped)
    stage2 = salted_grouped.map(
        lambda kv: (kv[0].rsplit("#", 1)[0], kv[1])).reduceByKey(
        lambda a, b: a + b, PARTITIONS).persist()
    load_summary("二次合并 reduceByKey", stage2)
    merged_map = dict(stage2.collect())
    print("  两阶段结果与直接聚合逐 key 一致=%s（direct=%d keys, merged=%d keys, top_count=%d）" % (
        direct_map == merged_map, len(direct_map), len(merged_map), merged_map.get(top_key, -1)))

    # 4) 失败路径 1：加盐后漏掉二次合并——结果被拆成 10 行，单行不是最终答案。
    partial = sorted(salted_grouped.filter(
        lambda kv: kv[0].startswith(top_key + "#")).collect())
    print("\n[失败路径 1：加盐后不做二次合并] 查 top_key=%s" % top_key)
    print("  直接聚合：1 行 %s=%d" % (top_key, direct_map[top_key]))
    print("  只有第一阶段的 %d 行：%s，求和=%d" % (
        len(partial), partial, sum(v for _, v in partial)))
    print("  第一阶段总 key 数=%d（直接聚合=%d）" % (
        salted_grouped.count(), len(direct_map)))

    # 5) 失败路径 2：需要按 key 去重的场景加盐，把同一个 key 当成多个 key。
    salted_pairs = sc.parallelize(
        ["%s#%d" % (k, s) for k, s in zip(keys, salt10)], 4)
    salted_distinct = salted_pairs.distinct().count()
    print("\n[失败路径 2：去重场景加盐]")
    print("  原始 key 去重数=%d；加盐后去重数=%d（被拆成多份，结果错了）" % (
        len(counts), salted_distinct))

    # 6) 空值倾斜：40000 条 null key 全部落到同一个分区；加随机后缀后散开。
    null_rdd = sc.parallelize([(None, 1)] * 40000, 4)
    null_grouped = null_rdd.groupByKey(PARTITIONS).mapValues(len)
    load_summary("null key 未处理 groupByKey", null_grouped)
    null_salted = sc.parallelize(
        [("null#%d" % (i % 100), 1) for i in range(40000)], 4)
    null_fixed = null_salted.groupByKey(PARTITIONS).mapValues(len)
    load_summary("null key 加 100 个随机后缀 groupByKey", null_fixed)

    # 7) join 倾斜与广播小表：小表 50 个 key，包含头部热 key。
    big_df = rdd.toDF(["k", "v"])
    small_df = spark.createDataFrame(
        [("k%04d" % i, "dim%d" % i) for i in range(50)], ["k", "d"])

    spark.conf.set("spark.sql.autoBroadcastJoinThreshold", "-1")
    smj = big_df.join(small_df, "k")
    smj_plan = smj._jdf.queryExecution().executedPlan().toString()
    smj_total = rows_per_partition("join 未广播（SortMergeJoin）", smj)
    print("  SortMergeJoin 计划含 BroadcastHashJoin=%s" % ("BroadcastHashJoin" in smj_plan))

    spark.conf.set("spark.sql.autoBroadcastJoinThreshold", "10MB")
    # 小表来自 Python list，Spark 估不出大小，必须显式 hint；有统计信息时阈值 10MB 会自动选广播。
    bhj = big_df.join(small_df.hint("broadcast"), "k")
    bhj_plan = bhj._jdf.queryExecution().executedPlan().toString()
    bhj_total = rows_per_partition("join 广播小表（BroadcastHashJoin）", bhj)
    print("  BroadcastHashJoin 计划含 BroadcastHashJoin=%s" % ("BroadcastHashJoin" in bhj_plan))
    print("  broadcast plan join 行=%s" % [
        line.strip() for line in bhj_plan.splitlines() if "Join" in line][:2])
    print("  两种 join 行数一致=%s（%d）" % (smj_total == bhj_total, bhj_total))

    # 回退开关说明：--mode baseline 关闭加盐，仍得到相同答案。
    print("\n回退开关：spark-submit skew_demo.py --mode baseline（不加盐，答案与两阶段一致）")
    sc.stop()


if __name__ == "__main__":
    main()