# 远程验证用：Node 22 + Debian bookworm 的 Chromium（headless）
FROM node:22-bookworm-slim
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends chromium fonts-liberation \
 && rm -rf /var/lib/apt/lists/*
ENV T737_CHROME=/usr/bin/chromium
WORKDIR /work