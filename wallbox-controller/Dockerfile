# Stage 1: Build the Go application
FROM golang:1.26.1-alpine AS builder

# Set the working directory
WORKDIR /app

# Copy go.mod and go.sum files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy the rest of the source code
COPY . .

# Build a statically linked binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o wallbox-controller .

# Stage 2: Runtime image
FROM alpine:latest

# Install runtime dependencies (ca-certificates for HTTPS, tzdata for timezone config)
RUN apk --no-cache add ca-certificates tzdata

# Set the working directory
WORKDIR /app

# Copy the binary from the builder stage
COPY --from=builder /app/wallbox-controller /app/wallbox-controller

# Create data directory and define environment defaults
ENV DATA_DIR=/app/data
ENV PORT=8080
RUN mkdir -p /app/data

# Expose port
EXPOSE 8080

# Run the binary
ENTRYPOINT ["/app/wallbox-controller"]
