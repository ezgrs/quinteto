FROM node:22-alpine AS build
WORKDIR /build/web
COPY package.json package-lock.json ./
RUN npm ci
COPY . ./
ARG QUINTETO_BASE
RUN npm run build

FROM caddy:2-alpine
COPY --from=build /build/web/dist/ /srv/
COPY Caddyfile /etc/caddy/Caddyfile
RUN chown -R 65532:65532 /data /config
USER 65532:65532
EXPOSE 8080
