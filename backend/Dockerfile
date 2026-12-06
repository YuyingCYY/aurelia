# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS builder
WORKDIR /src

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/aurelia-server ./cmd/server

FROM alpine:3.21
WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata wget \
    && adduser -D -u 10001 aurelia

COPY --from=builder /out/aurelia-server /app/aurelia-server

USER aurelia
EXPOSE 8080

ENTRYPOINT ["/app/aurelia-server"]
