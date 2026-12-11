# syntax=docker/dockerfile:1.7
# Tactly self-hosted web server — multi-stage, CGO-free, distroless.
#
#   docker build -t tactly .
#   docker run -d -p 8080:8080 -v tactly-data:/data tactly

FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json frontend/.npmrc ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS server
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X github.com/Pi3-l22/tactly/internal/version.Version=${VERSION}" \
    -o /out/tactly-server ./cmd/tactly-server \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.title="Tactly" \
      org.opencontainers.image.description="Open-source AI assistant for tactful replies — self-hosted web edition" \
      org.opencontainers.image.source="https://github.com/Pi3-l22/tactly" \
      org.opencontainers.image.licenses="MIT"
COPY --from=server /out/tactly-server /usr/local/bin/tactly-server
COPY --from=server --chown=nonroot:nonroot /out/data /data
ENV TACTLY_ADDR=:8080 \
    TACTLY_DATA_DIR=/data
VOLUME ["/data"]
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/usr/local/bin/tactly-server", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/tactly-server"]
