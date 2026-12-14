# Stage 1: Build Vue 3 frontend
FROM node:24-alpine AS frontend
WORKDIR /app/frontend
RUN corepack enable
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm build

# Stage 2: Build single-binary Go server (with embedded frontend) + scanner
FROM golang:1.25-alpine AS backend
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /app/frontend/dist ./internal/ui/dist
RUN CGO_ENABLED=0 go build -tags embed_ui -o /out/undie-server ./cmd/server && \
    CGO_ENABLED=0 go build -o /out/undie-scanner ./cmd/scanner

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=backend /out/undie-server /usr/local/bin/undie-server
COPY --from=backend /out/undie-scanner /usr/local/bin/undie-scanner
COPY migrations/ /app/migrations/
EXPOSE 9000
ENTRYPOINT ["undie-server"]
