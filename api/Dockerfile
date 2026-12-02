FROM golang:1.24-alpine AS builder

WORKDIR /build

COPY api/go.mod api/go.sum ./
RUN go mod download

COPY api/ ./

RUN CGO_ENABLED=0 GOOS=linux go build -o /api ./cmd/main.go

FROM alpine:3.20

WORKDIR /app
COPY --from=builder /api .

COPY web ./web

RUN mkdir -p /sockets && chmod 777 /sockets

ENV PORT=8000
ENV WEB_DIR=/app/web
ENV FETCHER_SOCKET=/sockets/fetcher.sock

EXPOSE 8000

CMD ["./api"]
