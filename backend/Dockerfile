# Build
FROM golang:1.25-alpine AS build
RUN apk add --no-cache git ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Runtime
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/server .
COPY migrations ./migrations
ENV MIGRATIONS_PATH=/app/migrations
EXPOSE 8080
RUN chown -R nobody:nobody /app
USER nobody:nobody
ENTRYPOINT ["/app/server"]
