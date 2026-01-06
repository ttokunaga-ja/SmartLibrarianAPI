# Build a small, static Go binary and run it
FROM golang:1.25 as builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Build server binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags "-s -w" -o /server ./cmd/server

# Minimal runtime image
FROM gcr.io/distroless/static
COPY --from=builder /server /server
EXPOSE 8080
ENTRYPOINT ["/server"]
