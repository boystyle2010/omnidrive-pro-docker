ARG ALPINE_VERSION=3.25

# Tailwind CSS v4: compiled once on the build machine (same CSS for every architecture). fancyindex/tailwind.input.css
# (+ odp-ui.css it imports) -> tailwind.css, the one stylesheet of the file screen.
FROM --platform=$BUILDPLATFORM node:lts-slim AS css
ARG TAILWIND_VERSION=4.3.5
WORKDIR /src
RUN npm init -y >/dev/null \
    && npm install --no-audit --no-fund --loglevel=error tailwindcss@${TAILWIND_VERSION} @tailwindcss/cli@${TAILWIND_VERSION}
COPY fancyindex ./fancyindex
RUN npx @tailwindcss/cli -i fancyindex/tailwind.input.css -o /out/tailwind.css --minify \
    && test -s /out/tailwind.css

# Go web server + API (server/, Go migration): built on the build machine for each target architecture (no QEMU).
# Default since wave 2 ("omnidrive" = web server, "omnidrive api" = API); ODP_SERVER=nginx goes back to nginx + the
# Python API (both stay in the image until wave 3).
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS web
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/omnidrive ./cmd/omnidrive

FROM alpine:${ALPINE_VERSION}

ARG NGINX_VERSION=1.30.9-r0
ARG APP_VERSION=1.1.24

LABEL maintainer="Minh Hua" \
      org.opencontainers.image.title="OmniDrive Pro (Standalone Docker)" \
      org.opencontainers.image.description="All-in-one Multi-Protocol Storage Hub (WebDAV, SMB/Samba, SFTP, FTP), Cloud IDE, Web Terminal, Disk Analytics & Share Links" \
      org.opencontainers.image.version="${APP_VERSION}" \
      org.opencontainers.image.icon="https://raw.githubusercontent.com/boystyle2010/omnidrive-pro-docker/main/icon.png"

ENV APP_VERSION=${APP_VERSION} \
    TZ=America/Denver

# Dấu vân tay phiên bản các gói Alpine quan trọng (Samba, OpenSSH, vsftpd, OpenSSL...). Workflow cập nhật giá trị
# này mỗi khi Alpine phát hành bản vá -> lớp cài gói bên dưới được build lại với 'apk upgrade'.
ARG APK_FINGERPRINT=5ae26d2645d02dc0

# Cài đặt toàn bộ các gói dịch vụ tương đương bản Home Assistant Add-on
RUN echo "Target nginx package: ${NGINX_VERSION} | packages: ${APK_FINGERPRINT}" \
    && apk update && apk upgrade --no-cache && \
    apk add --no-cache \
        bash \
        tzdata \
        jq \
        curl \
        git \
        zip \
        unzip \
        python3 \
        shadow \
        openssl \
        samba \
        samba-common-tools \
        openssh \
        vsftpd \
        nginx \
        nginx-mod-http-dav-ext \
        nginx-mod-http-fancyindex \
    && echo "Installed: $(nginx -v 2>&1)" \
    && mkdir -p /run/nginx /var/lib/nginx/tmp/client_body /var/webdav_root /data/wpro /usr/share/nginx/fancyindex /ssl

# Thư viện front-end (Ace, marked, DOMPurify, js-yaml, JSZip, pdf.js, xterm.js): ghim phiên bản + kiểm tra SHA-256,
# tự host trong image (không phụ thuộc CDN lúc chạy). Dùng chung vendor-fetch.sh với bản Home Assistant Add-on.
COPY vendor-fetch.sh /tmp/vendor-fetch.sh
RUN sh /tmp/vendor-fetch.sh /usr/share/nginx/fancyindex/vendor && rm -f /tmp/vendor-fetch.sh

# Copy FancyIndex UI & Login page
COPY fancyindex/ /usr/share/nginx/fancyindex/
# Built stylesheet in place of its sources (they are only inputs of the css stage)
COPY --from=css /out/tailwind.css /usr/share/nginx/fancyindex/tailwind.css
RUN cd /usr/share/nginx/fancyindex && rm -f tailwind.input.css odp-ui.css

# Copy icon.png vào làm Favicon và iOS Homescreen Icon
COPY icon.png /usr/share/nginx/fancyindex/icon.png
COPY icon.png /usr/share/nginx/fancyindex/apple-touch-icon.png

# Mã build = băm toàn bộ file giao diện (kể cả thư viện vendor): header/footer gắn ?v=<mã> vào link CSS/JS -> nginx cho
# lưu đệm 1 năm (immutable); image mới = mã mới = trình duyệt lấy file mới.
RUN ODP_BUILD=$(cd /usr/share/nginx/fancyindex && find . -type f | sort | xargs sha256sum | sha256sum | cut -c1-12) \
    && sed -i "s/__ODP_BUILD__/${ODP_BUILD}/g" /usr/share/nginx/fancyindex/header.html /usr/share/nginx/fancyindex/footer.html \
    && grep -q "content=\"${ODP_BUILD}\"" /usr/share/nginx/fancyindex/header.html && echo "UI build id: ${ODP_BUILD}"

COPY --from=web /out/omnidrive /usr/local/bin/omnidrive

# Copy script khởi chạy và làm sạch ký tự xuống dòng
COPY entrypoint.sh /entrypoint.sh
RUN sed -i 's/\r$//' /entrypoint.sh && chmod +x /entrypoint.sh

HEALTHCHECK --interval=30s --timeout=10s --start-period=20s --retries=3 \
    CMD (pgrep nginx >/dev/null || pgrep -f '^/usr/local/bin/omnidrive -' >/dev/null) && \
        (pgrep -f wpro_api.py >/dev/null || pgrep -f '^/usr/local/bin/omnidrive api' >/dev/null) || exit 1

EXPOSE 8090 445 2222 2121 21000-21002

VOLUME ["/data", "/storage", "/backup", "/ssl"]

ENTRYPOINT ["/entrypoint.sh"]
