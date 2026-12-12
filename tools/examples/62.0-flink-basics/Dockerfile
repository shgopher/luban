FROM flink:1.20.6-scala_2.12-java11

# 官方镜像只有 JRE（能跑、不能编译）和 bash；作业要用 javac 编一次，所以补一个 JDK。
# python3 只用来跑 feeder.py（造数据的小脚本），不参与 Flink 作业本身。
RUN apt-get update \
 && apt-get install -y --no-install-recommends openjdk-11-jdk-headless python3 \
 && rm -rf /var/lib/apt/lists/*

# 官方镜像的入口脚本会把进程降权成 flink(9999) 用户；checkpoint 的落盘目录要先给它写权限，
# 否则命名卷挂上来是 root 所有，作业一启动就报 "Failed to create directory for shared state"。
RUN mkdir -p /ckp && chown flink:flink /ckp

RUN javac -version && python3 --version
