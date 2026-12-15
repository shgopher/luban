#!/bin/bash
# 10.6 生产版探针：远程 Ubuntu + Hadoop 3.3.6，1 NN + 3 DN，
# 三个 DN 各在一个 network namespace（10.99.0.11/.12/.13），拓扑脚本映射到三个机架。
# 只在脚本自建的 /root/luban-10.6-verify-20261214 与 luban06* 网络设备中写，不动系统已有集群。
set -u
ROOT=/root/luban-10.6-verify-20261214
RUN=final2
HADOOP=/opt/luban-hadoop/hadoop-3.3.6
export JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64
export HADOOP_HOME=$HADOOP
export PATH=$JAVA_HOME/bin:$HADOOP/bin:$HADOOP/sbin:$PATH
export HADOOP_LOG_DIR=$ROOT/logs
export HADOOP_PID_DIR=$ROOT/pids
export HADOOP_CONF_DIR=$ROOT/conf-nn

# 停掉上一轮本脚本启动的服务（不动系统其它 Hadoop 进程）
for i in 1 2 3; do
  pid=$(cat "$ROOT/pids/dn$i"/hadoop-root-datanode.pid 2>/dev/null || true)
  [ -n "$pid" ] && kill -9 "$pid" >/dev/null 2>&1 || true
done
pid=$(cat "$ROOT/pids/hadoop-root-namenode.pid" 2>/dev/null || true)
[ -n "$pid" ] && kill -9 "$pid" >/dev/null 2>&1 || true

mkdir -p "$ROOT"/{conf-nn,conf-dn1,conf-dn2,conf-dn3,data/$RUN/nn,data/$RUN/dn1,data/$RUN/dn2,data/$RUN/dn3,logs,logs/dn1,logs/dn2,logs/dn3,pids/dn1,pids/dn2,pids/dn3,work}

# 独立网桥 + 三个 netns：让 NN 看到三个不同的源 IP，才能验证机架感知
ip link show luban06br >/dev/null 2>&1 || ip link add luban06br type bridge
ip addr add 10.99.0.1/24 dev luban06br 2>/dev/null || true
ip link set luban06br up
for i in 1 2 3; do
  h=luban06h$i; c=luban06c$i; ns=luban06dn$i; ip=10.99.0.$((i+10))
  if ! ip link show "$h" >/dev/null 2>&1 || ! ip link show "$c" >/dev/null 2>&1; then
    ip link del "$h" >/dev/null 2>&1 || true
    ip link del "$c" >/dev/null 2>&1 || true
    ip link add "$h" type veth peer name "$c"
  fi
  ip link set "$h" master luban06br
  ip link set "$h" up
  ip netns list | grep -qw "$ns" || ip netns add "$ns"
  ip link set "$c" netns "$ns"
  ip netns exec "$ns" ip link set lo up
  ip netns exec "$ns" ip addr add "$ip/24" dev "$c"
  ip netns exec "$ns" ip link set "$c" up
  ip netns exec "$ns" ip route replace default via 10.99.0.1
done

cat > "$ROOT/rack-topology.sh" <<'EOF'
#!/bin/bash
# IP -> 机架；生产上应由 CMDB/拓扑服务下发，不在主机名里猜
for ip in "$@"; do
  case "$ip" in
    10.99.0.11) echo /rack-a ;;
    10.99.0.12) echo /rack-b ;;
    10.99.0.13) echo /rack-c ;;
    *)          echo /default-rack ;;
  esac
done
EOF
chmod +x "$ROOT/rack-topology.sh"

cat > "$ROOT/conf-nn/core-site.xml" <<EOF
<configuration>
  <property><name>fs.defaultFS</name><value>hdfs://10.99.0.1:9002</value></property>
  <property><name>hadoop.tmp.dir</name><value>file://$ROOT/work</value></property>
</configuration>
EOF
cp "$ROOT/conf-nn/core-site.xml" "$ROOT/conf-dn1/core-site.xml"
cp "$ROOT/conf-nn/core-site.xml" "$ROOT/conf-dn2/core-site.xml"
cp "$ROOT/conf-nn/core-site.xml" "$ROOT/conf-dn3/core-site.xml"

cat > "$ROOT/conf-nn/hdfs-site.xml" <<EOF
<configuration>
  <property><name>dfs.replication</name><value>3</value></property>
  <property><name>dfs.blocksize</name><value>1048576</value></property>
  <property><name>dfs.namenode.name.dir</name><value>file://$ROOT/data/$RUN/nn</value></property>
  <property><name>dfs.namenode.rpc-address</name><value>10.99.0.1:9002</value></property>
  <property><name>dfs.namenode.http-address</name><value>10.99.0.1:9872</value></property>
  <property><name>dfs.namenode.datanode.registration.ip-hostname-check</name><value>false</value></property>
  <property><name>net.topology.script.file.name</name><value>$ROOT/rack-topology.sh</value></property>
  <property><name>dfs.permissions.enabled</name><value>false</value></property>
  <property><name>dfs.namenode.heartbeat.recheck-interval</name><value>2000</value></property>
</configuration>
EOF

for i in 1 2 3; do
  ip=10.99.0.$((i+10))
  cat > "$ROOT/conf-dn$i/hdfs-site.xml" <<EOF
<configuration>
  <property><name>dfs.replication</name><value>3</value></property>
  <property><name>dfs.datanode.data.dir</name><value>file://$ROOT/data/$RUN/dn$i</value></property>
  <property><name>dfs.datanode.address</name><value>0.0.0.0:$((50011+i))</value></property>
  <property><name>dfs.datanode.http.address</name><value>0.0.0.0:$((50075+i))</value></property>
  <property><name>dfs.datanode.ipc.address</name><value>0.0.0.0:$((50020+i))</value></property>
  <property><name>dfs.datanode.hostname</name><value>$ip</value></property>
  <property><name>dfs.namenode.rpc-address</name><value>10.99.0.1:9002</value></property>
  <property><name>dfs.namenode.datanode.registration.ip-hostname-check</name><value>false</value></property>
  <property><name>net.topology.script.file.name</name><value>$ROOT/rack-topology.sh</value></property>
  <property><name>dfs.permissions.enabled</name><value>false</value></property>
  <property><name>dfs.heartbeat.interval</name><value>1</value></property>
</configuration>
EOF
done

echo '== 版本 =='
java -version 2>&1 | head -2
hdfs version | head -1
echo '== 拓扑脚本自驾 =='
"$ROOT/rack-topology.sh" 10.99.0.11 10.99.0.12 10.99.0.13

echo '== 格式化 NameNode（只格式化自建目录） =='
hdfs namenode -format -force 2>&1 | tail -4

echo '== 启动进程 =='
hdfs --daemon start namenode
for i in 1 2 3; do
  ip netns exec luban06dn$i env \
    HADOOP_CONF_DIR="$ROOT/conf-dn$i" HADOOP_PID_DIR="$ROOT/pids/dn$i" \
    HADOOP_LOG_DIR="$ROOT/logs/dn$i" JAVA_HOME="$JAVA_HOME" \
    HADOOP_HOME="$HADOOP" PATH="$PATH" \
    hdfs --daemon start datanode
done
sleep 15
ps -eo pid,cmd | grep -E 'org.apache.hadoop.hdfs.server.(namenode.NameNode|datanode.DataNode)' | grep -v grep | awk '{print $1, $(NF-1), $NF}' | sort

echo '== 机架拓扑 =='
hdfs dfsadmin -printTopology 2>&1 | head -20
echo '== 节点上报 =='
hdfs dfsadmin -report 2>&1 | grep -E 'Name:|Rack:|Decommission Status' | head -20
