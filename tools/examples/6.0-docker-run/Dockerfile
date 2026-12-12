# 好顺序：变得慢的放前面，变得快的（每次提交都变的）放最后
FROM alpine:3.20

# ① 系统级依赖：一个月也不变一次，放最前
RUN apk add --no-cache ca-certificates tzdata

# ② 应用二进制：每次发版都变，放最后；改它只重建它这一层
ARG VERSION=dev
COPY bin/server /app

ENV VERSION=${VERSION} \
    PORT=8080 \
    DATA_DIR=/data

EXPOSE 8080

# 用 exec 形式（JSON 数组）：进程直接是 PID 1，SIGTERM 收得到
ENTRYPOINT ["/app"]
