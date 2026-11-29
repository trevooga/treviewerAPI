# Этап сборки
FROM golang:1.26.11-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o cinema-api ./cmd/server

FROM alpine:3.22

WORKDIR /app

RUN apk upgrade --no-cache libcrypto3 libssl3 zlib \
    && apk add --no-cache ca-certificates

COPY --from=builder /app/cinema-api .

EXPOSE 8080

CMD ["./cinema-api"]
