FROM flink:1.20.6-scala_2.12-java11

# 官方镜像只有 JRE，跑作业够用、javac 没有；生产版的两个 Java 类要在容器里编译一次，补 JDK。
RUN apt-get update \
 && apt-get install -y --no-install-recommends openjdk-11-jdk-headless \
 && rm -rf /var/lib/apt/lists/*

RUN javac -version
