#!/bin/bash
# 10.6 生产版采集：在 probe.sh 建好的三机架 HDFS 上量元数据与放置。
set -u
ROOT=/root/luban-10.6-verify-20261214
export JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64
export HADOOP_HOME=/opt/luban-hadoop/hadoop-3.3.6
export PATH=$JAVA_HOME/bin:$HADOOP_HOME/bin:$HADOOP_HOME/sbin:$PATH
export HADOOP_CONF_DIR=$ROOT/conf-nn
export HADOOP_LOG_DIR=$ROOT/logs
export HADOOP_PID_DIR=$ROOT/pids
HDFS=$HADOOP_HOME/bin/hdfs
NNPID=$(cat "$ROOT/pids/hadoop-root-namenode.pid")

"$HDFS" dfsadmin -safemode leave 2>/dev/null
echo '== A. 环境与拓扑 =='
hdfs version | head -1
cat /etc/os-release | head -2
"$HDFS" dfsadmin -printTopology 2>/dev/null

echo '== B. 元数据：3MiB 文件切成 3 块、每块 3 副本 =='
dd if=/dev/zero of="$ROOT/work/demo.bin" bs=1M count=3 status=none
"$HDFS" dfs -mkdir -p /demo
"$HDFS" dfs -put -f "$ROOT/work/demo.bin" /demo/demo.bin
"$HDFS" fsck /demo/demo.bin -files -blocks -locations 2>/dev/null | head -14

echo '== C. 副本 IP -> 机架（用 NameNode 的同一个拓扑脚本） =='
ips=$("$HDFS" fsck /demo/demo.bin -files -blocks -locations 2>/dev/null | grep -oE '10\.99\.0\.1[1-3]:500[0-9]+' | cut -d: -f1 | sort -u | tr '\n' ' ')
echo "副本节点 IP：$ips"
"$ROOT/rack-topology.sh" $ips

echo '== D. 元数据账：120 个小文件与 NameNode 常驻内存 =='
rss0=$(ps -o rss= -p "$NNPID" | tr -d ' ')
echo "写之前 NameNode RSS = ${rss0} KiB"
"$HDFS" dfs -mkdir -p /demo2 2>/dev/null
args=(); for i in $(seq -w 1 120); do args+=("/demo2/small-$i"); done
"$HDFS" dfs -touchz "${args[@]}" 2>/dev/null
rss1=$(ps -o rss= -p "$NNPID" | tr -d ' ')
out=$("$HDFS" fsck /demo2 -files 2>/dev/null)
echo "$out" | grep -E "Total files|Total blocks|Total size|Status"
"$HDFS" dfs -count /demo2 2>/dev/null
echo "写之后 NameNode RSS = ${rss1} KiB；增量 = $((rss1-rss0)) KiB"

echo '== E. 失败路径 1：请求 5 副本，但只有 3 个 DataNode =='
"$HDFS" dfs -D dfs.replication=5 -put -f "$ROOT/work/demo.bin" /demo/over.bin 2>&1 | head -3
"$HDFS" fsck /demo/over.bin -blocks 2>&1 | tail -4
"$HDFS" dfsadmin -report 2>/dev/null | grep -E 'Under replicated blocks|Blocks with corrupt replicas|Missing blocks' | head -3
echo '回滚：把 over.bin 的副本数改回 3'
"$HDFS" dfs -setrep -w 3 /demo/over.bin 2>/dev/null | tail -2
"$HDFS" dfsadmin -report 2>/dev/null | grep 'Under replicated blocks' | head -1

echo '== F. 失败路径 2：文件不存在（元数据查不到） =='
msg=$("$HDFS" dfs -put "$ROOT/work/definitely-not-here.bin" /demo/ 2>&1); rc=$?
echo "$msg" | grep -v WARNING | head -2
echo "exit=$rc"

echo '== G. 故障与回退：停掉 /rack-c 的 DataNode，再恢复 =='
dn3pid=$(cat "$ROOT/pids/dn3"/hadoop-root-datanode.pid)
kill -9 "$dn3pid" 2>/dev/null
sleep 12
"$HDFS" dfsadmin -printTopology 2>/dev/null | tail -4
"$HDFS" dfsadmin -report 2>/dev/null | grep -E 'Under replicated blocks|Live datanodes|Dead datanodes' | head -3
"$HDFS" fsck /demo/demo.bin -blocks 2>&1 | tail -2
ip netns exec luban06dn3 env JAVA_HOME="$JAVA_HOME" HADOOP_CONF_DIR="$ROOT/conf-dn3" \
  HADOOP_PID_DIR="$ROOT/pids/dn3" HADOOP_LOG_DIR="$ROOT/logs/dn3" \
  HADOOP_HOME="$HADOOP_HOME" PATH="$PATH" "$HDFS" --daemon start datanode 2>/dev/null
sleep 25
"$HDFS" dfsadmin -report 2>/dev/null | grep -E 'Under replicated blocks|Live datanodes|Dead datanodes' | head -3
"$HDFS" fsck /demo/demo.bin -blocks 2>&1 | tail -1

echo '== H. 收尾：只停本脚本启动的 NameNode（数据目录保留） =='
"$HDFS" --daemon stop namenode 2>/dev/null
echo done
