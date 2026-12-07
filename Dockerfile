FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM alpine:3.22

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 app \
    && mkdir -p /app/out \
    && chown app:app /app/out
COPY --from=builder /out/migrate /app/migrate

ENV REPORT_PATH=/app/out/migration-report.txt \
    DRY_RUN=true \
    SOURCE_PAGE_SIZE=1000

USER app
EXPOSE 8080

ENTRYPOINT ["/app/migrate"]
