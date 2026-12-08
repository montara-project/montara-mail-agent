# syntax=docker/dockerfile:1

# The web-ui SPA on nginx. Build from the repo root, since the app needs the
# workspace (packages/shared) and the root lockfile:
#   docker build -f apps/web-ui/deploy/Dockerfile \
#     --build-arg EDITION=cloud \
#     --build-arg API_URL=https://api.montaramail.web.id .
# API_URL can also be overridden at container startup via -e API_URL=...

FROM oven/bun:1.4.4-alpine AS build
WORKDIR /src

# Every workspace manifest must be present for a frozen install of the graph.
COPY package.json bun.lock bunfig.toml ./
COPY apps/api/package.json apps/api/
COPY apps/web-ui/package.json apps/web-ui/
COPY apps/main-web/package.json apps/main-web/
COPY apps/docs/package.json apps/docs/
COPY packages/shared/package.json packages/shared/
# No git in the build context: skip husky's prepare hook.
ENV HUSKY=0
RUN --mount=type=cache,target=/root/.bun/install/cache \
    bun install --frozen-lockfile --filter @montara-mail/web-ui

COPY packages/shared packages/shared
COPY apps/web-ui apps/web-ui

# Vite inlines VITE_* (and API_URL) into the public bundle: never pass secrets here.
# API_URL is the standalone API origin the browser calls (cross-origin); it can
# also be overridden at container startup via the API_URL environment variable.
ARG EDITION=cloud
ARG VITE_APP_NAME="Montara Mail"
ARG API_URL=""
ENV VITE_EDITION=$EDITION \
    VITE_APP_NAME=$VITE_APP_NAME \
    API_URL=$API_URL
RUN bun run --filter @montara-mail/web-ui build && test -f apps/web-ui/dist/index.html

# Static files only, as a non-root user on port 3000.
FROM nginxinc/nginx-unprivileged:1.29-alpine
ENV API_URL=""
COPY apps/web-ui/deploy/nginx.conf /etc/nginx/conf.d/default.conf
COPY --chmod=755 apps/web-ui/deploy/40-env.sh /docker-entrypoint.d/40-env.sh
COPY --from=build /src/apps/web-ui/dist /usr/share/nginx/html

EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
  CMD wget -qO /dev/null http://127.0.0.1:3000/ || exit 1
