#---------------------build frontend------------------------
FROM docker.io/library/node:22-alpine AS build_frontend
WORKDIR /app/frontend
RUN corepack enable
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm run build

# ---------------------build go--------------------
FROM golang:1.27.3-trixie AS builder_go
# TARGETARCH 由 BuildKit 按 --platform 注入；非 BuildKit 构建回退到构建镜像自身架构，
# 与下面的 runner 阶段保持一致。
ARG TARGETARCH
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=build_frontend /app/frontend/dist /app/frontend/dist

RUN go install github.com/swaggo/swag/cmd/swag@v1.16.6
RUN go generate ./...

RUN GOOS=linux GOARCH="${TARGETARCH:-$(go env GOARCH)}" CGO_ENABLED=0 \
    go build -ldflags="-s -w -X main.version=rolling" -o shadmin-runner

#-----------------upx shadmin-runner -----------------
FROM backplane/upx:20261109 AS compressor
WORKDIR /app
COPY --from=builder_go /app/shadmin-runner .
RUN upx --best --lzma shadmin-runner

#-------------------runner on debian--------------------------
FROM debian:trixie-slim AS runner
WORKDIR /app
COPY --from=compressor /app/shadmin-runner .
COPY --from=builder_go /app/.env.example .
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates && \
    rm -rf /var/lib/apt/lists/*
# 预建数据目录：命名卷挂载点若在镜像中不存在，dockerd 会以 root:root 创建，
# 非 root 进程（uid 1000）将无法写入。
RUN useradd -U -u 1000 appuser && \
    mkdir -p /app/.database /app/uploads && \
    chown -R 1000:1000 /app
USER 1000
EXPOSE 55667
CMD ["./shadmin-runner"]
