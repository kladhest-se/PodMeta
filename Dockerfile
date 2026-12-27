FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod *.go yt-dlp.asc go.sum ./
RUN CGO_ENABLED=0 go build -trimpath -o /podmeta .
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -m 0700 -o 10001 -g 10001 /data
COPY --from=build /podmeta /usr/local/bin/
ENV PODMETA_YTDLP=auto
USER 10001:10001
EXPOSE 18477
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["curl", "-fsS", "http://127.0.0.1:18477/health"]
ENTRYPOINT ["podmeta","-data","/data","-listen",":18477"]
