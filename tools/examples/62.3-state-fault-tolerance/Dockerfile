FROM flink:1.20.6-scala_2.12-java11
# 官方镜像只有 JRE，作业要 javac 编译，补 JDK；/ckp 预先给 flink 用户
RUN apt-get update \
 && apt-get install -y --no-install-recommends openjdk-11-jdk-headless \
 && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /ckp && chown flink:flink /ckp
