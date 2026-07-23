FROM golang:1.24.0-alpine3.21 AS build

ARG HTTP_PROXY
ARG HTTPS_PROXY
ARG NO_PROXY
ARG GOPROXY=https://goproxy.cn,direct

WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN set -eu; \
    attempt=1; \
    until HTTP_PROXY="${HTTP_PROXY}" HTTPS_PROXY="${HTTPS_PROXY}" NO_PROXY="${NO_PROXY}" \
      GOPROXY="${GOPROXY}" go mod download; do \
      if [ "$attempt" -ge 3 ]; then exit 1; fi; \
      sleep "$attempt"; \
      attempt=$((attempt + 1)); \
    done
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/bootstrap-admin ./cmd/bootstrap-admin && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/bootstrap-shipping-rate ./cmd/bootstrap-shipping-rate && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/bootstrap-catalog ./cmd/bootstrap-catalog && \
    printf '%s\n' \
      'package main' \
      'import ("net/http"; "os")' \
      'func main() { response, err := http.Get(os.Args[1]); if err != nil { os.Exit(1) }; defer response.Body.Close(); if response.StatusCode != http.StatusOK { os.Exit(1) } }' \
      > /tmp/healthcheck.go && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/healthcheck /tmp/healthcheck.go

FROM gcr.io/distroless/static-debian12:nonroot AS runtime

COPY --from=build /out/api /api
COPY --from=build /out/worker /worker
COPY --from=build /out/bootstrap-admin /bootstrap-admin
COPY --from=build /out/bootstrap-shipping-rate /bootstrap-shipping-rate
COPY --from=build /out/bootstrap-catalog /bootstrap-catalog
COPY --from=build /out/healthcheck /healthcheck
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/api"]
