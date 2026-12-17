# Always-on server with no sound of its own (-headless): every guest listens on
# their own device. Not for a laptop host (that needs mpv; run ./build.sh).
# Kept in deploy/ on purpose: a Dockerfile at the repo root makes Vercel build
# the whole repo as a container instead of the static page in web/.
#
#   docker build -f deploy/Dockerfile -t youbejam .   (from the repo root)
#   docker run -p 8080:8080 -v youbejam-data:/data \
#     -e YOUBEJAM_TOKEN=<admin token> -e YOUTUBE_API_KEY=<key, optional> \
#     -e YOUBEJAM_ORIGINS=<domain of the page, only if it is hosted elsewhere> youbejam
#
# Put it behind https (Fly.io, Railway, Caddy, Cloudflare...). -behind-proxy makes
# the client address come from the proxy's header; no visitor is ever the host,
# only whoever opens /?token=<YOUBEJAM_TOKEN>.

FROM node:24-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# vite writes to ../server/web/dist (embedded by the Go build below)
RUN npm run build

FROM golang:1.26-bookworm AS server
WORKDIR /src/server
COPY server/go.mod server/go.sum* ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -o /out/youbejam ./cmd/youbejam

FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl ffmpeg \
 && curl -fsSL https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux -o /usr/local/bin/yt-dlp \
 && chmod +x /usr/local/bin/yt-dlp \
 && apt-get purge -y curl && apt-get autoremove -y && rm -rf /var/lib/apt/lists/*
COPY --from=server /out/youbejam /usr/local/bin/youbejam
VOLUME /data
# the platform may set PORT itself; 8080 otherwise
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["youbejam", "-headless", "-behind-proxy", "-data", "/data"]
