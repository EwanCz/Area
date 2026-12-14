# The web client: built into static files, then served by nginx (docs/technology/frontend.md).
# Node 26 is the major the CI builds with; the patch and the Alpine release are pinned so the image is reproducible.
FROM node:26.15.0-alpine3.24 AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# The generated API client is committed, so the build needs nothing outside this folder.
RUN npm run build

# nginx-unprivileged runs as a non-root user (uid 101, numeric as Kubernetes'
# runAsNonRoot requires) and listens on 8080.
FROM nginxinc/nginx-unprivileged:1.30.6-alpine3.24
# The entrypoint of the image turns this template into the configuration of the server,
# with the DNS servers of the container filled in (see nginx.conf).
ENV NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1
COPY nginx.conf /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
