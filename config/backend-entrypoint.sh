#!/bin/sh
# Generates the backend gRPC TLS certificate on first start (TASK-19.1).
#
# The certificate directory is the named volume "grpctls" and is shared
# read-only with the frontend (TLS CA). The material is generated at
# runtime and never enters the repository or the image.
# shellcheck disable=SC3040  # busybox ash (alpine) supports pipefail
set -euo pipefail

cert_dir="${GRPC_TLS_DIR:-/run/grpc-tls}"
cert="$cert_dir/server.crt"
key="$cert_dir/server.key"

mkdir -p "$cert_dir"

if [ ! -s "$cert" ] || [ ! -s "$key" ]; then
    echo "backend-entrypoint: generating self-signed certificate in $cert_dir"
    openssl req -x509 -nodes -newkey rsa:2048 -days 365 \
        -keyout "$key" -out "$cert" \
        -subj "/CN=backend" \
        -addext "subjectAltName=DNS:backend,DNS:localhost,IP:127.0.0.1" \
        -addext "basicConstraints=critical,CA:TRUE"
    chmod 600 "$key"
    chmod 644 "$cert"
fi

exec /usr/local/bin/backend "$@"
