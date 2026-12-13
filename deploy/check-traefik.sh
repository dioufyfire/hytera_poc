#!/bin/bash
# Montre les réglages de Traefik utiles pour .env, et si le port de la voix est libre. Ne modifie rien.
set -uo pipefail
PORT=${1:-50001}

ID=$(docker ps --format '{{.ID}} {{.Image}}' | awk '$2 ~ /(^|\/)traefik(:|@|$)/ {print $1; exit}')
if [[ -z $ID ]]; then
  echo "Aucun conteneur Traefik en marche." >&2
  exit 1
fi
echo "Conteneur : $(docker inspect -f '{{.Name}} ({{.Config.Image}})' "$ID")"
echo
echo "TRAEFIK_NETWORK, au choix :"
docker inspect -f '{{range $name, $_ := .NetworkSettings.Networks}}  {{$name}}{{"\n"}}{{end}}' "$ID"

# Uniquement les noms, jamais les valeurs : la configuration peut contenir des secrets.
OPTIONS=$(docker inspect -f '{{range .Args}}{{println .}}{{end}}{{range .Config.Env}}{{println .}}{{end}}' "$ID" |
  sed 's/=.*//' | tr 'A-Z_' 'a-z.')
echo "TRAEFIK_ENTRYPOINT, au choix :"
grep -oE 'entrypoints\.[^.]+' <<< "$OPTIONS" | sed 's/.*\./  /' | sort -u
echo
echo "TRAEFIK_RESOLVER, au choix :"
grep -oE 'certificatesresolvers\.[^.]+' <<< "$OPTIONS" | sed 's/.*\./  /' | sort -u
echo
echo "Une liste vide veut dire que le réglage est dans un fichier de configuration de Traefik."
echo
if ss -Hlnu "sport = :$PORT" | grep -q .; then
  echo "Le port UDP $PORT est DÉJÀ PRIS : changer PTT_VOICE_PORT."
else
  echo "Le port UDP $PORT est libre."
fi
