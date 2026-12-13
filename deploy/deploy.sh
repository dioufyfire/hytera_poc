#!/bin/bash
# Installe ou met à jour PoC Pro sur un serveur, depuis ce poste.
#
#   ./deploy.sh utilisateur@serveur ptt.exemple.com     première fois
#   ./deploy.sh utilisateur@serveur                     mise à jour
#
# Le serveur doit avoir Docker, et l'utilisateur le droit de s'en servir. Les données ne sont jamais touchées.
set -euo pipefail
cd "$(dirname "$0")/.."

HOST=${1:?utilisateur@serveur manquant}
DOMAIN=${2:-}
if [[ -n $DOMAIN && ! $DOMAIN =~ ^[A-Za-z0-9.-]+$ ]]; then
  echo "Domaine invalide : $DOMAIN" >&2
  exit 1
fi

if ! ssh "$HOST" 'docker compose version && docker info && command -v rsync' >/dev/null; then
  echo "Docker ou rsync manque, ou n'est pas accessible, sur $HOST : voir deploy/README.md." >&2
  exit 1
fi

ssh "$HOST" 'mkdir -p pocpro'
# --delete ne concerne que ces dossiers ; .env et les sauvegardes sont exclus, donc conservés.
rsync -az --delete --exclude node_modules --exclude dist --exclude .env --exclude backups \
  --exclude 'ptt.json*' --exclude '*.pem' --exclude '/server/ptt-server' --exclude '/server/radio-sim' \
  server console-web deploy "$HOST:pocpro/"

ssh "$HOST" DOMAIN="$DOMAIN" bash -s <<'REMOTE'
set -euo pipefail
cd pocpro/deploy
if [[ ! -f .env ]]; then
  [[ -n $DOMAIN ]] || { echo "Première installation : ajouter le domaine à la commande." >&2; exit 1; }
  sed "s/^PTT_DOMAIN=.*/PTT_DOMAIN=$DOMAIN/" .env.example > .env
elif [[ -n $DOMAIN ]]; then
  sed -i "s/^PTT_DOMAIN=.*/PTT_DOMAIN=$DOMAIN/" .env
fi
docker compose build --pull ptt
docker compose run --rm --no-deps -T --entrypoint sh ptt -c '[ -f ptt.json ] || ptt-server init' </dev/null
docker compose up -d --wait --remove-orphans
docker compose ps
REMOTE
