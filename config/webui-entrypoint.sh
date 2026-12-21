#!/bin/sh
# Generates the WebUI TLS certificate on first start.
#
# Runs from /docker-entrypoint.d/ before nginx starts. The certificate
# directory is a named volume (webuitls), so the material survives a
# container restart but never enters the repository or the image.
set -eu

cert_dir="${WEBUI_CERT_DIR:-/etc/nginx/certs}"
cert="$cert_dir/webui.crt"
key="$cert_dir/webui.key"

mkdir -p "$cert_dir"

if [ ! -s "$cert" ] || [ ! -s "$key" ]; then
    echo "webui-entrypoint: generating self-signed certificate in $cert_dir"
    openssl req -x509 -nodes -newkey rsa:2048 -days 365 \
        -keyout "$key" -out "$cert" \
        -subj "/CN=localhost" \
        -addext "subjectAltName=DNS:localhost,IP:127.0.0.1"
    chmod 600 "$key"
fi
