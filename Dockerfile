# syntax=docker/dockerfile:1

# ---------- build stage ----------
FROM golang:1.26-alpine AS build
WORKDIR /src

# Git có thể cần cho một số module; ca-certificates để tải module qua HTTPS.
RUN apk add --no-cache git ca-certificates

# Cache layer cho dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source và build binary tĩnh (pgx là pure-Go nên CGO tắt được).
# -p=1 + GOGC thấp để giảm RAM đỉnh khi build trên builder free (tránh OOM kill).
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOGC=40 go build -p=1 -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# ---------- runtime stage ----------
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/api /app/api

# Render/Railway/Koyeb sẽ tự inject biến PORT; app đọc PORT (mặc định 8080).
EXPOSE 8080
ENTRYPOINT ["/app/api"]
