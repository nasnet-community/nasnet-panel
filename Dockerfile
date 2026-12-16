# syntax=docker/dockerfile:1.26

# Build the React frontend (Webpack)
FROM --platform=$BUILDPLATFORM node:20-alpine AS frontend
WORKDIR /workspace
COPY package*.json .npmrc ./
COPY frontend/package*.json ./frontend/
# @nasnet-community/ui is on GitHub Packages, which needs a token even for reads.
# Pass it as a build secret (CI: GITHUB_TOKEN; locally:
# docker build --secret id=npm_token,env=NODE_AUTH_TOKEN .). The .npmrc holding
# it is written and removed in this step, so it never lands in a layer.
RUN --mount=type=secret,id=npm_token,env=NODE_AUTH_TOKEN \
    set -eu; \
    if [ -z "${NODE_AUTH_TOKEN:-}" ]; then echo "npm_token secret is missing" >&2; exit 1; fi; \
    printf '//npm.pkg.github.com/:_authToken=%s\n' "$NODE_AUTH_TOKEN" > /root/.npmrc; \
    npm ci --no-audit --no-fund; \
    rm -f /root/.npmrc
COPY frontend/ ./frontend/
# on empty BACKEND_URL, SPA uses relative URLs, hitting the same origin/port the container is exposed on
ENV BACKEND_URL=""
RUN npm run build

# Build the Go backend with the embedded SPA
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS gobuilder
ARG TARGETOS TARGETARCH TARGETVARIANT
# Overridden by the release/snapshot workflows; the default only applies to
# ad-hoc local builds that pass no --build-arg.
ARG APP_VERSION=v0.0.0-dev
RUN apk add --no-cache ca-certificates upx
WORKDIR /workspace/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /workspace/frontend/dist ./internal/web/dist
# CI sets this to a hash of router_key_secret. BuildKit leaves secrets out of the
# cache key, so this is what makes a rotated secret rebuild the binary. When it is
# set, a missing secret fails the build.
ARG ROUTER_KEY_FINGERPRINT=""
RUN --mount=type=secret,id=router_key_secret,required=false \
    set -eu; \
    ROUTER_KEY_SECRET=$(cat /run/secrets/router_key_secret 2>/dev/null || true); \
    if [ -n "$ROUTER_KEY_FINGERPRINT" ] && [ -z "$ROUTER_KEY_SECRET" ]; then echo "router_key_secret is missing" >&2; exit 1; fi; \
    if [ "$TARGETARCH" = "arm" ] && [ -n "$TARGETVARIANT" ]; then export GOARM=${TARGETVARIANT#v}; fi; \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
      go build -trimpath \
      -ldflags="-w -s -extldflags '-static' -X nasnet-panel/internal/buildinfo.Version=${APP_VERSION} -X nasnet-panel/internal/buildinfo.RouterKeySecret=${ROUTER_KEY_SECRET}" \
      -tags=netgo,production \
      -o /out/app ./cmd/api; \
    upx --best --lzma /out/app

# Minimal runtime on busybox:musl that gives a ~1.4MB base + a shell for `docker exec`
FROM busybox:musl AS production
COPY --from=gobuilder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=gobuilder /out/app /app
ENV PORT=80 HTTPS_PORT=443 GO_ENV=production ENVIRONMENT=production GOMAXPROCS=1 SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
EXPOSE 80 443
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD wget -qO- http://127.0.0.1/health
ENTRYPOINT ["/app"]
