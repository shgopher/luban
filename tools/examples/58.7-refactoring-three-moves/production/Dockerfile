FROM debian:12-slim
# 只装一个包：sqlite3 命令行（Debian 12 自带 3.40.1）
RUN apt-get update \
    && apt-get install -y --no-install-recommends sqlite3 \
    && rm -rf /var/lib/apt/lists/*
CMD ["sqlite3", "--version"]