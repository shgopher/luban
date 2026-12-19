FROM golang:1.27.1-bookworm AS build
WORKDIR /src
COPY . .
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
RUN go vet ./... \
 && go build -o /out/rec ./cmd/rec \
 && go build -o /out/feature ./cmd/feature \
 && go build -o /out/seed ./cmd/seed \
 && go build -o /out/bench ./cmd/bench

FROM scratch
WORKDIR /app
COPY --from=build /out/ /app/
CMD ["/app/rec"]