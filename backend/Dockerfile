FROM golang:1.24.0-alpine3.21 AS build

WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN set -eu; \
    attempt=1; \
    until GOPROXY=http://proxy.golang.org go mod download; do \
      if [ "$attempt" -ge 3 ]; then exit 1; fi; \
      sleep "$attempt"; \
      attempt=$((attempt + 1)); \
    done
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/api /api
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/api"]
