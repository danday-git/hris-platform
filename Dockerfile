# syntax=docker/dockerfile:1

FROM golang:1.27.5-alpine AS builder

WORKDIR /src
RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rukuno-api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rukuno-migrate ./cmd/migrate

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S rukuno && adduser -S -G rukuno rukuno

WORKDIR /app
COPY --from=builder /out/rukuno-api /usr/local/bin/rukuno-api
COPY --from=builder /out/rukuno-migrate /usr/local/bin/rukuno-migrate
COPY --from=builder /src/migrations /app/migrations

RUN mkdir -p /app/storage && chown -R rukuno:rukuno /app
USER rukuno

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/rukuno-api"]
