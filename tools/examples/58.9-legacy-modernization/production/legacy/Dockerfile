# 构建阶段用钉死版本的 Go 工具链；运行阶段用 scratch（空镜像，只放静态二进制）
FROM golang:1.27.1-bookworm AS build
WORKDIR /src
COPY main.go .
RUN CGO_ENABLED=0 GO111MODULE=off go build -o /out/legacy ./main.go

FROM scratch
COPY --from=build /out/legacy /legacy
ENV PORT=8080
ENTRYPOINT ["/legacy"]
