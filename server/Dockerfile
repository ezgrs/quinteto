FROM golang:1.26-alpine AS build
WORKDIR /build/server
RUN apk add --no-cache ca-certificates
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/quinteto ./cmd/quinteto

FROM scratch
WORKDIR /app
COPY --from=build /out/quinteto /app/quinteto
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/quinteto", "-addr", "0.0.0.0:8080", "-web="]
