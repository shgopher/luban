#!/bin/bash
# 只重采「停一个机架的 DataNode → 欠副本 → 恢复」这一段
set -u
ROOT=/root/luban-10.6-verify-20261214
export JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64
export HADOOP_HOME=/opt/luban-hadoop/hadoop-3.3.6
export PATH=$JAVA_HOME/bin:$HADOOP_HOME/bin:$HADOOP_HOME/sbin:$PATH
export HADOOP_CONF_DIR=$ROOT/conf-nn
export HADOOP_LOG_DIR=$ROOT/logs
export HADOOP_PID_DIR=$ROOT/pids
HDFS=$HADOOP_HOME/bin/hdfs

"$HDFS" --daemon start namenode 2>/dev/null
sleep 12
"$HDFS" dfsadmin -safemode leave 2>/dev/null

echo '== 故障前 =='
"$HDFS" dfsadmin -report 2>/dev/null | grep -E 'Under replicated blocks|Live datanodes|Dead datanodes' | head -3
"$HDFS" fsck /demo/demo.bin -blocks 2>&1 | tail -1

dn3pid=$(cat "$ROOT/pids/dn3"/hadoop-root-datanode.pid)
echo "kill -9 $dn3pid （这是 /rack-c 的 DataNode，本脚本自己启动的进程）"
kill -9 "$dn3pid" 2>/dev/null
sleep 50
echo '== 故障后：欠副本 =='
"$HDFS" dfsadmin -printTopology 2>/dev/null | grep -E 'Rack:|In Service|Down' | head -8
"$HDFS" dfsadmin -report 2>/dev/null | grep -E 'Under replicated blocks|Live datanodes|Dead datanodes' | head -3
"$HDFS" fsck /demo/demo.bin -blocks 2>&1 | tail -2

ip netns exec luban06dn3 env JAVA_HOME="$JAVA_HOME" HADOOP_CONF_DIR="$ROOT/conf-dn3" \
  HADOOP_PID_DIR="$ROOT/pids/dn3" HADOOP_LOG_DIR="$ROOT/logs/dn3" \
  HADOOP_HOME="$HADOOP_HOME" PATH="$PATH" "$HDFS" --daemon start datanode 2>/dev/null
sleep 35
echo '== 恢复后 =='
"$HDFS" dfsadmin -report 2>/dev/null | grep -E 'Under replicated blocks|Live datanodes|Dead datanodes' | head -3
"$HDFS" fsck /demo/demo.bin -blocks 2>&1 | tail -1
"$HDFS" --daemon stop namenode 2>/dev/null
echo done
