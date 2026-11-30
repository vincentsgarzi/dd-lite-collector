# syntax=docker/dockerfile:1

FROM golang:1.27-alpine3.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/collector ./cmd/collector

FROM alpine:3.24
RUN apk add --no-cache ca-certificates \
    && adduser -D -H -u 10001 collector
COPY --from=build /out/collector /usr/local/bin/collector
COPY collector.example.yaml /etc/dd-lite/collector.yaml
USER 10001
EXPOSE 8126
ENTRYPOINT ["/usr/local/bin/collector", "-config", "/etc/dd-lite/collector.yaml"]
