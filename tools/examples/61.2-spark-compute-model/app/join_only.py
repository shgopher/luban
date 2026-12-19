# join 策略实测：默认自动广播 -> 关闭阈值退化 SortMergeJoin -> 恢复默认阈值
import sys, time
from pyspark.sql import SparkSession

records, dim = sys.argv[1], sys.argv[2]
spark = SparkSession.builder.appName("61.2-join-strategy").getOrCreate()
sc = spark.sparkContext
spark.conf.set("spark.sql.shuffle.partitions", "4")
spark.conf.set("spark.sql.files.maxPartitionBytes", "5m")
big = spark.read.text(records).selectExpr("split(value, ' ')[0] as key", "value as payload")
small = spark.read.text(dim).selectExpr("split(value, ' ')[0] as key", "split(value, ' ')[1] as name")

def run(name):
    sc.setJobDescription(name)
    df = big.join(small, "key")
    plan = [l.strip() for l in df._jdf.queryExecution().executedPlan().toString().splitlines() if "Join" in l]
    t = time.time()
    n = df.count()
    print("JOB %s count=%d elapsed_s=%.1f plan=%s" % (name, n, time.time() - t, plan))

run("join-broadcast")
spark.conf.set("spark.sql.autoBroadcastJoinThreshold", "-1")
run("join-shuffle")
spark.conf.set("spark.sql.autoBroadcastJoinThreshold", "10485760")
run("join-rollback")
spark.stop()
