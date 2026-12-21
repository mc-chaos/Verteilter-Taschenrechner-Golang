# syntax=docker/dockerfile:1
# WebUI edge image. The static assets and the nginx config are baked into the
# image instead of bind-mounted: a bind mount with :z is relabeled only when
# the container is created, so every later file change gets the caller's MCS
# category and nginx answers 403 (Permission denied) until a --force-recreate.
# Build from the repository root:
#   podman build -f config/webui.Containerfile .
FROM docker.io/library/nginx:1.27.0-alpine
COPY webui/ /usr/share/nginx/html/
COPY config/nginx.conf /etc/nginx/conf.d/default.conf
