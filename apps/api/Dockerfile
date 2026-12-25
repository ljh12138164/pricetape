FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/pricetape ./cmd/pricetape

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget
WORKDIR /app
COPY --from=builder /out/pricetape /app/pricetape
COPY config/sources.yaml /app/config/sources.yaml
COPY migrations /app/migrations
EXPOSE 8091
ENTRYPOINT ["/app/pricetape"]
CMD ["serve"]
