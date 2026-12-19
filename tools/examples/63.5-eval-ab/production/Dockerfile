FROM golang:1.27.1-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/abservice . && \
    CGO_ENABLED=0 go build -trimpath -o /out/loadgen ./cmd/loadgen

FROM debian:12-slim
RUN useradd -r -u 10001 app
COPY --from=build /out/abservice /usr/local/bin/abservice
COPY --from=build /out/loadgen /usr/local/bin/loadgen
USER app
EXPOSE 8080
ENTRYPOINT ["abservice"]