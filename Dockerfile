FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY . .
RUN go mod download && go build -o engine ./cmd/server

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/engine .
COPY internal/redis/scripts/ internal/redis/scripts/
EXPOSE 8080
CMD ["./engine"]
