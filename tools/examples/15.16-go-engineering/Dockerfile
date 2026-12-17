FROM golang:1.27.1-bookworm AS build
WORKDIR /src
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
ARG BUILT_AT=unknown
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w \
      -X example.com/goeng/internal/version.Version=${VERSION} \
      -X example.com/goeng/internal/version.Commit=${COMMIT} \
      -X example.com/goeng/internal/version.BuiltAt=${BUILT_AT}" \
    -o /out/api ./cmd/api

FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/api /app/api
USER app
EXPOSE 8080
ENTRYPOINT ["/app/api", "-addr", "0.0.0.0:8080", "-json"]
