FROM docker.io/library/golang:1.27-trixie AS go
FROM docker.io/library/ubuntu:24.04
COPY --from=go /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:/usr/sbin:/usr/bin:/sbin:/bin DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates gcc g++ libc6-dev pkg-config libgtk-4-dev libwebkitgtk-6.0-dev libpcsclite-dev git rpm && rm -rf /var/lib/apt/lists/*
