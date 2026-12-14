# Stage 1: Build Vue 3 frontend on the builder host
FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS frontend
WORKDIR /app/frontend
RUN corepack enable
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm build

# Stage 2: Cross-compile Go server (with embedded frontend) + scanner
FROM --platform=$BUILDPLATFORM golang:bookworm AS backend
ARG TARGETOS
ARG TARGETARCH
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /app/frontend/dist ./internal/ui/dist
RUN GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -tags embed_ui -o /out/undie-server ./cmd/server && \
    GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o /out/undie-scanner ./cmd/scanner

# Stage 3: Minimal Debian slim non-root runtime image
FROM debian:bookworm-slim
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates tzdata && \
    rm -rf /var/lib/apt/lists/* && \
    groupadd -g 10001 undie && \
    useradd -u 10001 -g 10001 -M -s /usr/sbin/nologin undie
WORKDIR /app
ENV UNDIE_ENV=production
COPY --from=backend /out/undie-server /usr/local/bin/undie-server
COPY --from=backend /out/undie-scanner /usr/local/bin/undie-scanner
COPY migrations/ /app/migrations/
USER 10001:10001
EXPOSE 9000
ENTRYPOINT ["undie-server"]
