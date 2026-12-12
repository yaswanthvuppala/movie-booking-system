# Stage 1: Build static Go binary
FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY internal/ internal/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/cinebook-api ./cmd/api

# Stage 2: Minimal runtime image with CA certs for outbound HTTPS (Razorpay)
FROM alpine:3.20

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=builder /out/cinebook-api /app/cinebook-api
RUN mkdir -p /app/uploads/posters

EXPOSE 8080

ENTRYPOINT ["/app/cinebook-api"]
