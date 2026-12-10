# syntax=docker/dockerfile:1

FROM golang:1.27-bookworm AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/paywallet ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=builder /out/paywallet /app/paywallet
COPY migrations /app/migrations
COPY api /app/api
ENV NODE_ENV=production
EXPOSE 5000
USER nonroot:nonroot
ENTRYPOINT ["/app/paywallet"]
