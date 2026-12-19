FROM golang:1.27.1-bookworm
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /usr/local/bin/saasctl . && gofmt -l main.go
CMD ["saasctl"]
