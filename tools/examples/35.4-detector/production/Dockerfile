FROM golang:1.27.1-alpine
WORKDIR /app
COPY go.mod main.go ./
RUN go build -trimpath -o /usr/local/bin/probe .
EXPOSE 18054
# Docker 只有一个健康检查位，默认盯 /readyz；要演示 liveness 失败时改成 /livez。
# 成功响应体含 "ok"，503/500 的响应体不含，所以 grep 把 HTTP 错误码变成非零退出。
HEALTHCHECK --interval=1s --timeout=1s --retries=2 \
  CMD wget -q -O - "http://127.0.0.1:18054${HEALTHCHECK_PATH:-/readyz}" 2>/dev/null | grep -q "ok" || exit 1
ENTRYPOINT ["/usr/local/bin/probe"]
