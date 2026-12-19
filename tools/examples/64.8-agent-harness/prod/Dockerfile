FROM golang:1.27.1-bookworm

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -o /app/mcp-server ./cmd/server \
 && CGO_ENABLED=0 go build -o /app/harness ./cmd/harness

ENV MCP_SERVER=/app/mcp-server \
    WORKSPACE_ROOT=/work/workspace