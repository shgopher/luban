# 61.2 生产版：一次 SparkContext 内依次跑 groupByKey / reduceByKey / cache / 热点 key 对比
import sys, time
from pyspark import SparkConf, SparkContext

records, skew = sys.argv[1], sys.argv[2]
conf = SparkConf().setAppName("61.2-compute-model")
sc = SparkContext(conf=conf)

def job(name, fn):
    sc.setJobDescription(name)
    t = time.time()
    out = fn()
    print("JOB", name, "elapsed_s=%.1f" % (time.time() - t), "RESULT", out)

# 1) groupByKey：每个 key 的 100 个 value（90 字节载荷）全部跨分区
def gbk():
    rdd = sc.textFile(records, 4)
    pairs = rdd.map(lambda line: (line.split(" ", 1)[0], line.split(" ", 1)[1]))
    res = pairs.groupByKey().mapValues(lambda vs: sum(len(v) for v in vs)).collect()
    return ("SUM", sum(v for _, v in res), "KEYS", len(res))
job("groupByKey", gbk)

# 2) reduceByKey：先算每条载荷长度（窄依赖），再在 map 端按 key 局部求和
def rbk():
    rdd = sc.textFile(records, 4)
    pairs = rdd.map(lambda line: (line.split(" ", 1)[0], len(line.split(" ", 1)[1])))
    res = pairs.reduceByKey(lambda a, b: a + b).collect()
    return ("SUM", sum(v for _, v in res), "KEYS", len(res))
job("reduceByKey", rbk)

# 3) 同一个派生 RDD 跑两个 action：不缓存 vs 缓存
rdd0 = sc.textFile(records, 4).map(lambda l: (l.split(" ", 1)[0], 1))
sc.setJobDescription("cache-off-1"); c1 = rdd0.count(); print("CACHE_OFF_1", c1)
sc.setJobDescription("cache-off-2"); c2 = rdd0.count(); print("CACHE_OFF_2", c2)

rdd1 = sc.textFile(records, 4).map(lambda l: (l.split(" ", 1)[0], 1)).persist()
sc.setJobDescription("cache-on-1"); print("CACHE_ON_1", rdd1.count())
sc.setJobDescription("cache-on-2"); print("CACHE_ON_2", rdd1.count())
rdd1.unpersist()

# 4) 热点 key：90% 记录集中到 hot，groupByKey 后看 4 个 reduce task 的倾斜
def skew_job():
    rdd = sc.textFile(skew, 4)
    pairs = rdd.map(lambda line: (line.split(" ", 1)[0], line.split(" ", 1)[1]))
    res = pairs.groupByKey().mapValues(lambda vs: sum(len(v) for v in vs)).collect()
    return ("SUM", sum(v for _, v in res), "KEYS", len(res))
job("skew-groupByKey", skew_job)

sc.stop()
