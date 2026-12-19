FROM golang:1.27.1-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
RUN CGO_ENABLED=0 go build -trimpath -o /out/recsvc .

FROM scratch
COPY --from=build /out/recsvc /recsvc
EXPOSE 8080
ENTRYPOINT ["/recsvc"]