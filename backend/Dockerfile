FROM golang:1.24.0-alpine3.21 AS build

WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    printf '%s\n' \
      'package main' \
      'import ("net/http"; "os")' \
      'func main() { response, err := http.Get(os.Args[1]); if err != nil { os.Exit(1) }; defer response.Body.Close(); if response.StatusCode != http.StatusOK { os.Exit(1) } }' \
      > /tmp/healthcheck.go && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/healthcheck /tmp/healthcheck.go

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/api /api
COPY --from=build /out/healthcheck /healthcheck
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/api"]
