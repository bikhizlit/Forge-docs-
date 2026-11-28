FROM golang:1.23-bookworm AS build
WORKDIR /src
COPY . .
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/docuforge-api ./cmd/server

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates chromium poppler-utils imagemagick tesseract-ocr && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/docuforge-api /app/docuforge-api
RUN mkdir -p /app/uploads && chown -R 65532:65532 /app
USER 65532:65532
EXPOSE 8090
ENTRYPOINT ["/app/docuforge-api"]
