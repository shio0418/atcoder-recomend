FROM golang:1.26 AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -o migrate ./cmd/migrate
RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -o classify ./cmd/classify
RUN CGO_ENABLED=0 GOOS=linux go build -o embed ./cmd/embed

FROM alpine:latest
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=builder /app/api /app/migrate ./
COPY --from=builder /app/migration ./migration
COPY --from=builder /app/server ./server
COPY --from=builder /app/classify ./classify
COPY --from=builder /app/embed ./embed

EXPOSE 8080
CMD ["./api"]
