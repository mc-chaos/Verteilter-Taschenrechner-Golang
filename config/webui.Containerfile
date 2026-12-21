# syntax=docker/dockerfile:1
# WebUI edge image. The static assets and the nginx config are baked into the
# image instead of bind-mounted: a bind mount with :z is relabeled only when
# the container is created, so every later file change gets the caller's MCS
# category and nginx answers 403 (Permission denied) until a --force-recreate.
# Build from the repository root:
#   podman build -f config/webui.Containerfile .
FROM docker.io/library/nginx:1.27.0-alpine
# openssl is needed by the entrypoint to create the self-signed certificate.
RUN apk add --no-cache openssl
COPY webui/ /usr/share/nginx/html/
COPY config/nginx.conf /etc/nginx/conf.d/default.conf
COPY config/webui-entrypoint.sh /docker-entrypoint.d/40-tls-certs.sh
RUN chmod 755 /docker-entrypoint.d/40-tls-certs.sh
