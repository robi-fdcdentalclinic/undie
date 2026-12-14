# Stage 1: Build Vue 3 frontend on the builder host
FROM --platform=$BUILDPLATFORM node:24-alpine AS frontend
WORKDIR /app/frontend
RUN corepack enable
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm build

# Stage 2: Cross-compile Go server (with embedded frontend) + scanner
FROM --platform=$BUILDPLATFORM golang:alpine AS backend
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

# Stage 3: Minimal non-root runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -S -D -H -u 10001 undie
WORKDIR /app
COPY --from=backend /out/undie-server /usr/local/bin/undie-server
COPY --from=backend /out/undie-scanner /usr/local/bin/undie-scanner
COPY migrations/ /app/migrations/
USER 10001:10001
EXPOSE 9000
ENTRYPOINT ["undie-server"]
