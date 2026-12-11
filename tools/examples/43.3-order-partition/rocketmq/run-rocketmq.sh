#!/usr/bin/env bash
# 43.3 顺序与分区：RocketMQ 5.3.1 的顺序队列对照实验。
#
# 前置：
#   1) 镜像 apache/rocketmq:5.3.1
#   2) 网络与两个容器（broker 的 brokerIP1 写的是容器内网地址 172.29.0.11，
#      客户端也在同一个网络里跑，所以三处地址一致）：
#      docker network create --subnet 172.29.0.0/24 rmq-net
#      docker run -d --name rmqnamesrv --network rmq-net -p 9876:9876 apache/rocketmq:5.3.1 sh mqnamesrv
#      docker run -d --name rmqbroker --network rmq-net --ip 172.29.0.11 \
#        -p 10911:10911 -p 10909:10909 \
#        -e JAVA_OPT_EXT="-Xms512m -Xmx512m -Xmn256m -XX:MaxDirectMemorySize=256m" \
#        -v "$PWD/broker.conf:/tmp/broker.conf:ro" apache/rocketmq:5.3.1 sh mqbroker -c /tmp/broker.conf
#   3) 宿主机先编译一次（客户端在容器里跑，classpath 用镜像自带的 lib）：
#      docker run --rm --network rmq-net -v "$PWD:/src" --entrypoint sh apache/rocketmq:5.3.1 \
#        -c 'cd /src && mkdir -p out && /opt/java/openjdk/bin/javac -cp "/home/rocketmq/rocketmq-5.3.1/lib/*" -d out OrderDemo.java'
set -euo pipefail
cd "$(dirname "$0")"
IMG=apache/rocketmq:5.3.1
LIB=/home/rocketmq/rocketmq-5.3.1/lib
S=$(date +%H%M%S)
T="t-ord-$S"

J() { # 在容器里跑客户端：$1=mode $2=orderId $3=条数 $4=起始序号
  docker run --rm --network rmq-net -v "$PWD:/src" -e NAMESRV_ADDR=rmqnamesrv:9876 \
    --entrypoint sh "$IMG" -c "cd /src && /opt/java/openjdk/bin/java -cp 'out:$LIB/*' OrderDemo $1 $T $2 $3 ${4:-1}"
}
ADMIN() { docker exec rmqbroker sh mqadmin "$@" -n rmqnamesrv:9876 -c DefaultCluster 2>&1 | tail -1; }

echo "== 环境 =="
docker exec rmqbroker sh -c 'ls /home/rocketmq | head -1'
ADMIN updateTopic -t "$T" -r 4 -w 4

echo
echo "== 1. 同一个 orderId 的消息进同一条队列（MessageQueueSelector） =="
J produce 42 5 1

echo
echo "== 2. 消费端：并发监听器 vs 顺序监听器 =="
J produce 42 195 6 >/dev/null
echo "--- 并发监听器（20 个线程抢同一队列） ---"
J concurrent 42 200 1
echo "--- 顺序监听器（broker 端队列锁 + 单队列单线程） ---"
J orderly 42 200 1

echo
echo "== 3. 扩队列 4 -> 8，同一个 orderId 换到哪条队列 =="
ADMIN updateTopic -t "$T" -r 8 -w 8
J produce 42 5 201
