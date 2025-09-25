# Stage 1: Build the Go binary
FROM golang:1.24-alpine AS builder

# Switch to http repositories to avoid SSL issues
RUN sed -i 's/https/http/' /etc/apk/repositories

# Install ca-certificates to enable TLS verification for module downloads
RUN apk update && apk add --no-cache ca-certificates

# Set the Current Working Directory inside the container
WORKDIR /app

# Copy go.mod and go.sum files to the workspace
COPY go.mod ./

# Set GOPROXY to use http to avoid SSL issues
ENV GOPROXY=http://proxy.golang.org,direct

# Download all dependencies. Dependencies will be cached if the go.mod and go.sum files are not changed
RUN go mod tidy

# Copy the source code into the container
COPY . .

# Build the Go app
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o /app/service-b .

# Stage 2: Create the final, smaller image
FROM alpine:latest

# Switch to http repositories to avoid SSL issues
RUN sed -i 's/https/http/' /etc/apk/repositories
# Install ca-certificates in the final image for runtime HTTPS requests
RUN apk update && apk add --no-cache ca-certificates

# Update the certificate store
RUN update-ca-certificates

WORKDIR /root/

# Copy the pre-built binary from the builder stage
COPY --from=builder /app/service-b .

# Set environment variables
ENV WEATHER_API_KEY=4b88ea5a0cd64e43a86212247251909
ENV OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318

# Expose port 8081 to match the application
EXPOSE 8081

# Command to run the executable
CMD ["./service-b"]
