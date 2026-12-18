#!/bin/bash
# Copie les données d'une instance et garde 30 jours. À lancer sur le serveur, chaque nuit avec cron.
#
#   ./backup.sh          instance de deploy/.env, copiée dans backups/
#   ./backup.sh <id>     instance créée par new-instance.sh, copiée dans backups/<id>/
set -euo pipefail
cd "$(dirname "$0")"
umask 077
if [[ ${1:-pocpro} == pocpro ]]; then
  ENV=.env DIR=backups
else
  ENV=instances/$1/.env DIR=backups/$1
  [[ -f $ENV ]] || { echo "Instance $1 inconnue." >&2; exit 1; }
fi
mkdir -p "$DIR"
FILE=$DIR/ptt-$(date +%F).json
docker compose --env-file "$ENV" exec -T ptt cat /data/ptt.json > "$FILE.tmp"
[[ -s $FILE.tmp ]]
mv "$FILE.tmp" "$FILE"
# Absent tant qu'aucun message n'a été envoyé.
if docker compose --env-file "$ENV" exec -T ptt cat /data/messages.json > "$FILE.tmp" 2>/dev/null; then
  mv "$FILE.tmp" "${FILE/ptt-/messages-}"
else
  rm -f "$FILE.tmp"
fi
find "$DIR" -maxdepth 1 \( -name 'ptt-*.json' -o -name 'messages-*.json' \) -mtime +30 -delete
