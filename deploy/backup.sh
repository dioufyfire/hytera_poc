#!/bin/bash
# Copie les données dans backups/ et garde 30 jours. À lancer sur le serveur, chaque nuit avec cron.
set -euo pipefail
cd "$(dirname "$0")"
umask 077
mkdir -p backups
FILE=backups/ptt-$(date +%F).json
docker compose exec -T ptt cat /data/ptt.json > "$FILE.tmp"
[[ -s $FILE.tmp ]]
mv "$FILE.tmp" "$FILE"
find backups -name 'ptt-*.json' -mtime +30 -delete
