# Build stage
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64

# Build the applications
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -a -installsuffix cgo -o sandbox-api ./cmd/api && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -a -installsuffix cgo -o sandbox-migrate ./cmd/migrate

# Runtime stage
FROM gcr.io/distroless/static-debian13:nonroot

WORKDIR /home/nonroot/

# Copy the binaries from builder
COPY --from=builder /app/sandbox-api .
COPY --from=builder /app/sandbox-migrate .

# Expose port
EXPOSE 8080

# Run the application
CMD ["./sandbox-api"]
