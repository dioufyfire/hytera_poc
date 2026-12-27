# Image du serveur, avec la console web. À construire depuis la racine du dépôt.

FROM node:24-alpine AS console
WORKDIR /src
RUN npm install -g pnpm@11.25.0
COPY console-web/package.json console-web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY console-web/ ./
# Historique git : la console affiche sa version (0.1.<commits>), pour vérifier une mise à jour
RUN apk add --no-cache git
COPY .git ./.git
RUN pnpm build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags=-s -o /ptt-server ./cmd/ptt-server

FROM alpine:3.23
RUN adduser -D -u 10001 ptt && install -d -o ptt -g ptt -m 700 /data /keys
COPY --from=server /ptt-server /usr/local/bin/
COPY --from=console /src/dist /console
USER ptt
WORKDIR /data
VOLUME ["/data", "/keys"]
ENTRYPOINT ["ptt-server"]
CMD ["serve", "-behind-proxy", "-listen", ":8080", "-voice", ":50001", "-console", "/console", "-history-key", "/keys/history.key"]
