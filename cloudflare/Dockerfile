FROM --platform=$BUILDPLATFORM node:24-alpine AS cli
WORKDIR /opt/cloudflare
COPY cloudflare/package.json cloudflare/package-lock.json ./
RUN npm ci --omit=dev --omit=optional --ignore-scripts --no-audit --no-fund && npm cache clean --force

FROM node:24-alpine
LABEL org.opencontainers.image.title="NodeHub Cloudflare browser authorization"
LABEL org.opencontainers.image.source="https://github.com/mini3535/nodehub"
LABEL org.opencontainers.image.licenses="Apache-2.0"
COPY --from=cli /opt/cloudflare /opt/cloudflare
COPY LICENSE THIRD_PARTY_NOTICES.txt /licenses/
COPY --chown=10001:10001 deploy/data/ /data/
COPY nodehub /nodehub
USER 10001:10001
ENV ADDR=0.0.0.0:8787 DATA_DIR=/data REQUIRE_SETUP_KEY=true
EXPOSE 8787
HEALTHCHECK --interval=30s --start-period=330s --timeout=5s --retries=3 CMD ["/nodehub","-healthcheck"]
ENTRYPOINT ["/nodehub"]
