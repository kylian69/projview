# Image du serveur projview. Contexte de construction : racine du dépôt.
#   docker build -f server/Dockerfile -t projview-server .

# 1. Interface web
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# 2. Binaire Go (sans CGO), avec l'interface embarquée
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/ internal/
COPY server/ server/
COPY --from=web /src/web/dist/ server/internal/ui/dist/
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/projview-server ./server/cmd/projview-server \
 && mkdir -p /out/data

# 3. Image finale minimale, utilisateur non root (uid 65532)
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/projview-server /projview-server
# /data appartient à nonroot : un volume nommé neuf hérite de ces droits.
COPY --from=build --chown=65532:65532 /out/data /data
ENV PROJVIEW_ADDR=:8090 \
    PROJVIEW_DB=/data/projview.db
EXPOSE 8090 8443
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/projview-server", "healthcheck"]
ENTRYPOINT ["/projview-server"]
CMD ["serve"]
