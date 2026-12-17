ARG GO_IMAGE=golang:1.27.1-bookworm
FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY main.go .
RUN GO111MODULE=off CGO_ENABLED=0 go build -o /out/backend main.go

FROM scratch
COPY --from=build /out/backend /backend
EXPOSE 8080
ENTRYPOINT ["/backend"]
