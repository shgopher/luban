FROM golang:1.27.1-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY main.go ./
RUN CGO_ENABLED=0 go build -o /app/adserver .

FROM alpine:3.20
COPY --from=build /app/adserver /app/adserver
COPY candidates.json /app/candidates.json
ENV ADDR=:8081 REDIS_ADDR=redis:6379 CANDIDATES=/app/candidates.json
EXPOSE 8081
ENTRYPOINT ["/app/adserver"]