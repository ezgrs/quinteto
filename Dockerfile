FROM node:22-alpine AS web
WORKDIR /build/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS server
WORKDIR /build/server
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/quinteto ./cmd/quinteto

FROM scratch
WORKDIR /app
COPY --from=server /out/quinteto /app/quinteto
COPY --from=web /build/web/dist /app/web
COPY content/catalog.json /app/content/catalog.json
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/quinteto", "-addr", "0.0.0.0:8080", "-catalog", "/app/content/catalog.json", "-web", "/app/web"]
