FROM golang:1.26-alpine AS builder
WORKDIR /src

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/server .

FROM alpine:3.21.3 AS runtime
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=builder /out/server /app/server
COPY --from=builder /src/web /app/web

ENV PORT=8080
EXPOSE 8080
USER 65532:65532

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/server"]
