FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS ui
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY *.go ./
COPY internal/ internal/
COPY examples/nodes.yaml examples/nodes.yaml
COPY --from=ui /src/web/dist ./web/dist
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags='-s -w' -o /out/nodehub .

FROM scratch
LABEL org.opencontainers.image.title="NodeHub" org.opencontainers.image.licenses="Apache-2.0"
LABEL org.opencontainers.image.source="https://github.com/mini3535/nodehub"
LABEL org.opencontainers.image.description="轻量自托管节点管理与订阅转换面板，支持 Mihomo、OpenClash 和 sing-box。"
COPY LICENSE THIRD_PARTY_NOTICES.txt /licenses/
COPY --chown=10001:10001 deploy/data/ /data/
COPY --from=build /out/nodehub /nodehub
USER 10001:10001
ENV ADDR=0.0.0.0:8787 DATA_DIR=/data REQUIRE_SETUP_KEY=true
EXPOSE 8787
HEALTHCHECK --interval=30s --start-period=330s --timeout=5s --retries=3 CMD ["/nodehub","-healthcheck"]
ENTRYPOINT ["/nodehub"]
