# --- build stage: compiles the Go binary (also used to run the tests) ---
FROM golang:1.23-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0

# Download dependencies first so this layer is cached between code changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# --- runtime stage: a small image with just the binary ---
FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/server /usr/local/bin/server
USER app
EXPOSE 8080
CMD ["server"]
