# Stage 1: Build static Go binary with embedded Admin Web
FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/familyagent-server ./cmd/server

# Stage 2: Minimal runtime (~20MB total, includes ca-certificates for Gemini & HK Govt APIs)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && mkdir -p /opt/familyagent/data
WORKDIR /opt/familyagent
COPY --from=builder /out/familyagent-server /opt/familyagent/familyagent-server

ENV API_LISTEN_ADDR=0.0.0.0:8080 \
    ADMIN_LISTEN_ADDR=127.0.0.1:8081 \
    DATA_DIR=/opt/familyagent/data

EXPOSE 8080 8081
VOLUME ["/opt/familyagent/data"]
ENTRYPOINT ["/opt/familyagent/familyagent-server"]
